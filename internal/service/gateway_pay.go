package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"paymentcenter/internal/model"
)

// 网关支付错误。
var (
	ErrGatewayMerchantInvalid             = errors.New("gateway merchant invalid")
	ErrGatewaySiteInvalid                 = errors.New("gateway site invalid")
	ErrGatewayRouteInvalid                = errors.New("gateway route invalid")
	ErrGatewayChannelDisabled             = errors.New("gateway channel disabled")
	ErrGatewayAccountUnavailable          = errors.New("gateway account unavailable")
	ErrGatewayPlatformUnsupported         = errors.New("gateway platform unsupported")
	ErrGatewayStripeFailed                = errors.New("gateway stripe failed") // 路1遗留：直连 Checkout 失败；路2 走 ErrGatewaySiteBFailed
	ErrGatewayAccountStripeKeyMissing     = errors.New("gateway account stripe key missing")
	ErrGatewayAccountWebhookSecretMissing = errors.New("gateway account webhook secret missing")
	ErrGatewaySiteBFailed                 = errors.New("gateway site b failed")
	ErrGatewayAmountIntercepted           = errors.New("gateway amount intercepted")
	ErrGatewayDailyLimitReached           = errors.New("gateway daily limit reached")
	ErrGatewaySuccessLimitReached         = errors.New("gateway success limit reached")
	ErrGatewayAccessDenied                = errors.New("gateway access denied")
	ErrGatewayBrandWordDenied             = errors.New("gateway brand word denied")
)

// GatewayPayRequest 网关支付内部订单字段（由 A 站入参映射而来）。
type GatewayPayRequest struct {
	MerchantOrder string
	MerchantSite  string
	Amount        int64
	Currency      string
	ReturnURL     string
	NotifyURL     string
	CancelURL     string
	ResultURL     string
	Subject       string
	SiteMode      string
	OrderDetails  gatewayOrderDetails
	ShopyyVerify  ShopyyNotifyVerifySnapshot
	CustomerName  string
	CustomerEmail string
	CustomerPhone string
	CustomerIP    string
	BillCountry   string
	BillState     string
	BillCity      string
	BillZip       string
	BillAddress   string
	ShipCountry   string
	ShipState     string
	ShipCity      string
	ShipZip       string
	ShipAddress   string
	OrderGoods    string // 商品快照 JSON
}

// GatewayPayQuery 网关路由参数。
type GatewayPayQuery struct {
	Channel string
	Group   string
}

// GatewayPay A 站经网关创建支付并落库订单，按通道所属平台分发。
func (a *App) GatewayPay(req GatewayPayRequest, q GatewayPayQuery, secretKey string) (CreateOrderResponse, error) {
	secretKey = strings.TrimSpace(secretKey)
	merchantOrder := strings.TrimSpace(req.MerchantOrder)
	if secretKey == "" {
		a.appendOrderLog("", 0, merchantOrder, model.OrderLogTypeFailLog, "商户密钥无效")
		return CreateOrderResponse{}, ErrGatewayMerchantInvalid
	}
	merchant, err := a.validateGatewayMerchant(secretKey)
	if err != nil {
		a.appendOrderLog("", 0, merchantOrder, model.OrderLogTypeFailLog, "商户密钥无效")
		return CreateOrderResponse{}, err
	}
	siteDomain, err := a.validateGatewaySiteA(merchant, req.MerchantSite)
	if err != nil {
		a.appendOrderLog("", merchant.ID, merchantOrder, model.OrderLogTypeFailLog, "A站未审核或不属于该商户")
		return CreateOrderResponse{}, err
	}

	a.appendOrderLog("", merchant.ID, merchantOrder, model.OrderLogTypeRecord, "开始解析网关路由")
	route, err := a.resolveGatewayRoute(q, firstNonEmpty(req.BillCountry, req.ShipCountry))
	if err != nil {
		a.appendOrderLog("", merchant.ID, merchantOrder, model.OrderLogTypeFailLog, "网关路由无效，请检查 channel 或 group 参数")
		return CreateOrderResponse{}, err
	}
	channel := route.Channel
	account := route.Account
	platform, err := a.validateGatewayChannel(channel)
	if err != nil {
		a.appendOrderLog("", merchant.ID, merchantOrder, model.OrderLogTypeFailLog, "通道已禁用")
		return CreateOrderResponse{}, err
	}
	if err := validateGatewayAccount(platform, account); err != nil {
		msg := "暂无可用通道账号"
		if errors.Is(err, ErrGatewayAccountStripeKeyMissing) {
			msg = "通道账号未配置 Stripe 私钥"
		} else if errors.Is(err, ErrGatewayAccountWebhookSecretMissing) {
			msg = "通道账号未配置 Webhook 密钥"
		} else if errors.Is(err, ErrGatewayPlatformUnsupported) {
			msg = "当前仅支持 Stripe 直连" // 路1遗留文案
		}
		a.appendOrderLog("", merchant.ID, merchantOrder, model.OrderLogTypeFailLog, msg)
		return CreateOrderResponse{}, err
	}
	a.appendOrderLog("", merchant.ID, merchantOrder, model.OrderLogTypeRecord,
		"通道账号 ["+strconv.FormatUint(uint64(account.ID), 10)+"] 验证通过")

	if err := a.applyAccessLimits(
		req.Currency,
		firstNonEmpty(req.BillCountry, req.ShipCountry),
		"",
		collectAccessLimitRules(route),
	); err != nil {
		a.appendOrderLog("", merchant.ID, merchantOrder, model.OrderLogTypeFailLog, err.Error())
		return CreateOrderResponse{}, err
	}
	if err := a.applyDisableBrandWords(channel, req.Subject, req.OrderGoods); err != nil {
		a.appendOrderLog("", merchant.ID, merchantOrder, model.OrderLogTypeFailLog, err.Error())
		return CreateOrderResponse{}, err
	}

	limitedAmount, limitLog, err := a.applyAmountLimits(req.Amount, req.Currency, collectAmountLimitRules(route))
	if err != nil {
		a.appendOrderLog("", merchant.ID, merchantOrder, model.OrderLogTypeFailLog, err.Error())
		return CreateOrderResponse{}, err
	}
	if limitLog != "" {
		a.appendOrderLog("", merchant.ID, merchantOrder, model.OrderLogTypeRecord, limitLog)
	}
	req.Amount = limitedAmount

	if err := a.applyDailyLimits(req.Amount, req.Currency, collectDailyLimitRules(route)); err != nil {
		a.appendOrderLog("", merchant.ID, merchantOrder, model.OrderLogTypeFailLog, err.Error())
		return CreateOrderResponse{}, err
	}
	if err := a.applySuccessLimits(collectSuccessLimitRules(route), merchant.ID, req.CustomerEmail); err != nil {
		a.appendOrderLog("", merchant.ID, merchantOrder, model.OrderLogTypeFailLog, err.Error())
		return CreateOrderResponse{}, err
	}

	now := time.Now().UTC()
	orderID := "pc_" + strconv.FormatInt(now.UnixNano(), 10)
	verifyJSON, err := json.Marshal(req.ShopyyVerify)
	if err != nil {
		return CreateOrderResponse{}, err
	}
	siteBID := account.SiteBID
	siteBDomain := ""
	var siteB *model.SiteB
	if siteBID > 0 {
		item, siteErr := a.store.GetSiteBByID(siteBID)
		if siteErr != nil && !isNotFound(siteErr) {
			return CreateOrderResponse{}, siteErr
		}
		if siteErr == nil && item != nil {
			siteB = item
			siteBDomain = strings.TrimSpace(item.Domain)
		}
	}
	usdDiff := a.calcMerchantUsdDiff(req.Amount, req.Currency, merchant.RateDiff)
	settleRate := normalizeChannelSettleRate(channel.SettleRate)
	settleAmount := calcSettleAmount(req.Amount, settleRate)
	order := &model.Order{
		ID:               orderID,
		MerchantOrder:    merchantOrder,
		MerchantSite:     siteDomain,
		MerchantID:       merchant.ID,
		Channel:          channel.Name,
		ChannelAccountID: account.ID,
		ChannelGroupID:   0,
		SiteBID:          siteBID,
		SiteB:            siteBDomain,
		Provider:         platform.Code,
		Amount:           req.Amount,
		Currency:         strings.ToLower(strings.TrimSpace(req.Currency)),
		ReturnURL:        strings.TrimSpace(req.ReturnURL),
		ResultURL:        strings.TrimSpace(req.ResultURL),
		CancelURL:        strings.TrimSpace(req.CancelURL),
		NotifyURL:        strings.TrimSpace(req.NotifyURL),
		NotifyVerify:     string(verifyJSON),
		UsdDiff:          &usdDiff,
		SettleRate:       settleRate,
		SettleAmount:     settleAmount,
		Status:           model.OrderStatusCreated,
		CustomerName:     strings.TrimSpace(req.CustomerName),
		CustomerEmail:    strings.TrimSpace(req.CustomerEmail),
		CustomerPhone:    strings.TrimSpace(req.CustomerPhone),
		CustomerIP:       strings.TrimSpace(req.CustomerIP),
		BillCountry:      strings.TrimSpace(req.BillCountry),
		BillState:        strings.TrimSpace(req.BillState),
		BillCity:         strings.TrimSpace(req.BillCity),
		BillZip:          strings.TrimSpace(req.BillZip),
		BillAddress:      strings.TrimSpace(req.BillAddress),
		ShipCountry:      strings.TrimSpace(req.ShipCountry),
		ShipState:        strings.TrimSpace(req.ShipState),
		ShipCity:         strings.TrimSpace(req.ShipCity),
		ShipZip:          strings.TrimSpace(req.ShipZip),
		ShipAddress:      strings.TrimSpace(req.ShipAddress),
		OrderGoods:       strings.TrimSpace(req.OrderGoods),
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if route.Group != nil {
		order.ChannelGroupID = route.Group.ID
	}
	if err := a.store.SaveOrder(order); err != nil {
		a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog, "订单落库失败: "+err.Error())
		return CreateOrderResponse{}, err
	}
	a.appendOrderLogFromOrder(order, model.OrderLogTypeRecord, "订单已创建，开始请求 B 站创建支付跳转")

	checkout, err := a.createGatewayCheckout(platform, channel, account, siteB, order, req)
	if err != nil {
		order.Status = model.OrderStatusFailed
		order.ErrorMessage = err.Error()
		order.UpdatedAt = time.Now().UTC()
		_ = a.store.SaveOrder(order)
		a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog, "创建支付跳转失败: "+err.Error())
		a.appendOrderLogFromOrder(order, model.OrderLogTypeFailRecord, "更新订单状态为 failed")
		if isSiteBUnreachable(err) {
			a.closeChannelAccountIfSiteBUnreachable(order.ChannelAccountID, err)
			a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog, "B站打不开，已关闭通道账号")
		} else {
			a.handleReturnKeywordsCloseAccount(order, err.Error())
		}
		return CreateOrderResponse{}, err
	}

	order.Status = model.OrderStatusPending
	order.CheckoutURL = checkout.CheckoutURL
	order.ProviderRef = checkout.ProviderRef
	order.UpdatedAt = time.Now().UTC()
	if err := a.store.SaveOrder(order); err != nil {
		a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog, "更新待支付状态失败: "+err.Error())
		return CreateOrderResponse{}, err
	}
	a.appendOrderLogFromOrder(order, model.OrderLogTypeRecord,
		fmt.Sprintf(`开始跳转链接:{"code":2,"pay_code":%d,"pay_skip_url":"%s","pay_html_type":%d}`,
			checkout.PayCode, checkout.CheckoutURL, checkout.PayHTMLType))
	a.appendOrderLogFromOrder(order, model.OrderLogTypeRecord, "更新订单状态为 pending")
	return CreateOrderResponse{
		OrderID:     order.ID,
		Status:      string(order.Status),
		CheckoutURL: order.CheckoutURL,
		PayCode:     checkout.PayCode,
		PayHTMLType: checkout.PayHTMLType,
	}, nil
}
