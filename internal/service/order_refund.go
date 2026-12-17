package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"paymentcenter/internal/model"
)

var (
	ErrOrderRefundNotFound      = errors.New("order not found")
	ErrOrderRefundStatusInvalid = errors.New("order status not refundable")
	ErrOrderRefundNoProviderRef = errors.New("order missing payment intent")
	ErrOrderRefundNoSiteB       = errors.New("order missing site b")
)

type siteBRefundResponse struct {
	Code json.RawMessage `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

// RefundOrder 管理端发起全额退款：读 B 站 config.refund_url，POST 壳包/saas 退款入口。
func (a *App) RefundOrder(orderID, operator string) (*model.Order, error) {
	orderID = strings.TrimSpace(orderID)
	if orderID == "" {
		return nil, ErrOrderRefundNotFound
	}
	order, err := a.store.GetOrder(orderID)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrOrderRefundNotFound
		}
		return nil, err
	}
	if order.Status == model.OrderStatusRefunded {
		return order, nil
	}
	if order.Status == model.OrderStatusRefunding {
		return order, nil
	}
	if order.Status != model.OrderStatusPaid {
		return nil, ErrOrderRefundStatusInvalid
	}
	providerRef := strings.TrimSpace(order.ProviderRef)
	if providerRef == "" || !strings.HasPrefix(providerRef, "pi_") {
		return nil, ErrOrderRefundNoProviderRef
	}
	if order.SiteBID == 0 && strings.TrimSpace(order.SiteB) == "" {
		return nil, ErrOrderRefundNoSiteB
	}

	siteB, err := a.resolveOrderSiteB(order)
	if err != nil {
		return nil, err
	}

	refundPath, err := a.resolveSiteBRefundPath(siteB, operator)
	if err != nil {
		return nil, err
	}
	target := siteBPublicURL(siteB.Domain, refundPath)
	payMajor := stripeMinorToMajor(order.Amount, order.Currency)
	payAmountText := formatShopyyPayAmount(payMajor)
	acctCtx := a.loadRefundAccountContext(order)
	body := map[string]interface{}{
		"invoice":            order.ID,
		"transaction_number": providerRef,
		"pay_amount":         payMajor,
	}
	// saas 退款要求原订单 access_token（与 hop 签发一致），放 header api-token 或 JSON。
	apiToken := ""
	if siteBUsesSaaSCheck(siteB) {
		apiToken = a.issueSiteBAccessToken(order.ID)
		body["access_token"] = apiToken
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	logRequest := refundSystemLogRequest(payload, acctCtx)

	a.appendOrderLogFromOrder(order, model.OrderLogTypeRecord, fmt.Sprintf(
		"发起退款：操作人：%s；账号：%s；Stripe账号：%s；Stripe邮箱：%s；目标：%s；pi：%s；amount：%s %s",
		firstNonEmpty(operator, "-"),
		firstNonEmpty(acctCtx.LocalLabel, "-"),
		firstNonEmpty(acctCtx.StripeID, "-"),
		firstNonEmpty(acctCtx.StripeEmail, firstNonEmpty(acctCtx.StripeErr, "未返回")),
		target, providerRef, payAmountText, strings.ToUpper(order.Currency),
	))

	var respBody []byte
	if apiToken != "" {
		respBody, err = postSiteBJSONWithAPIToken(target, apiToken, payload)
	} else {
		respBody, err = postSiteBJSON(target, payload)
	}
	if err != nil {
		failMsg := "退款请求失败: " + err.Error()
		a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog, failMsg)
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionOrderRefund, target, logRequest, "",
			refundSystemLogMessage(order.ID, acctCtx, failMsg), false)
		return nil, fmt.Errorf("退款请求失败: %w", err)
	}

	var raw siteBRefundResponse
	if err := json.Unmarshal(respBody, &raw); err != nil {
		failMsg := "退款返回不是 JSON: " + truncateNotifyBody(respBody)
		a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog, failMsg)
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionOrderRefund, target, logRequest, string(respBody),
			refundSystemLogMessage(order.ID, acctCtx, failMsg), false)
		return nil, fmt.Errorf("退款返回不是 JSON")
	}
	code, _ := parseFlexibleInt(raw.Code)
	msg := strings.TrimSpace(raw.Msg)
	if msg == "" {
		msg = truncateNotifyBody(respBody)
	}

	// 壳包：code=2 受理；saas：兼容 code=1/2。
	accepted := code == 2
	if siteBUsesSaaSCheck(siteB) {
		accepted = code == 1 || code == 2
	}
	if !accepted {
		failMsg := "退款失败: " + msg
		a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog, failMsg)
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionOrderRefund, target, logRequest, string(respBody),
			refundSystemLogMessage(order.ID, acctCtx, failMsg), false)
		return nil, fmt.Errorf("退款失败: %s", msg)
	}

	order.Status = model.OrderStatusRefunding
	order.ErrorMessage = firstNonEmpty(msg, "退款中")
	// 若回包里 Stripe refund 已是 succeeded，直接标已退款（拆分版 notify.php 可能把 status=4 改成 2）。
	if refundStatusSucceeded(raw.Data) {
		order.Status = model.OrderStatusRefunded
		order.ErrorMessage = "已退款"
	}
	order.UpdatedAt = time.Now().UTC()
	if err := a.store.SaveOrder(order); err != nil {
		return nil, err
	}
	okMsg := "退款受理成功: " + msg + "，订单状态=" + string(order.Status)
	a.appendOrderLogFromOrder(order, model.OrderLogTypeRecord, okMsg)
	a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionOrderRefund, target, logRequest, string(respBody),
		refundSystemLogMessage(order.ID, acctCtx, okMsg), true)
	return order, nil
}

func (a *App) resolveOrderSiteB(order *model.Order) (*model.SiteB, error) {
	if order.SiteBID > 0 {
		siteB, err := a.store.GetSiteBByID(order.SiteBID)
		if err == nil {
			return siteB, nil
		}
		if !isNotFound(err) {
			return nil, err
		}
	}
	domain := strings.TrimSpace(order.SiteB)
	if domain == "" {
		return nil, ErrOrderRefundNoSiteB
	}
	siteB, err := a.store.FindSiteBByDomain(domain)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrOrderRefundNoSiteB
		}
		return nil, err
	}
	return siteB, nil
}

func (a *App) resolveSiteBRefundPath(siteB *model.SiteB, operator string) (string, error) {
	operator = firstNonEmpty(operator, "refund")
	normalize := func(path string) string {
		path = strings.TrimSpace(path)
		if path == "" {
			return ""
		}
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		return path
	}

	if siteBUsesSaaSCheck(siteB) {
		cfg, _, err := a.fetchSiteBSaaSConfig(siteB, operator)
		if err == nil {
			if path := normalize(cfg["refund_url"]); path != "" {
				return path, nil
			}
		}
		dir := strings.Trim(strings.TrimSpace(siteB.RunDirectory), "/")
		if dir == "" {
			dir = model.SiteBDefaultRunDirectory
		}
		// 文档默认：传 dir 未显式指定时为 /<dir>/refund。
		return "/" + dir + "/refund", nil
	}

	cfg, _, err := a.fetchSiteBShellConfig(siteB, operator)
	if err == nil {
		if path := normalize(cfg["refund_url"]); path != "" {
			return path, nil
		}
	}
	// 旧站 config 可能没有 refund_url，拆分版默认伪装路径。
	return "/refund_page", nil
}

func refundStatusSucceeded(raw json.RawMessage) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}
	var asMap map[string]interface{}
	if err := json.Unmarshal(raw, &asMap); err != nil {
		return false
	}
	status, _ := asMap["status"].(string)
	return strings.EqualFold(strings.TrimSpace(status), "succeeded")
}

type refundAccountContext struct {
	AccountID    uint
	LocalLabel   string
	StripeID     string
	StripeEmail  string
	StripeName   string
	StripeErr    string
}

// loadRefundAccountContext 本地通道账号 + 用 sk_ 拉 Stripe 官方账号（失败只记原因，不阻断退款）。
func (a *App) loadRefundAccountContext(order *model.Order) refundAccountContext {
	out := refundAccountContext{}
	if a == nil || a.store == nil || order == nil || order.ChannelAccountID == 0 {
		return out
	}
	out.AccountID = order.ChannelAccountID
	acc, err := a.store.GetChannelAccountByID(order.ChannelAccountID)
	if err != nil || acc == nil {
		out.LocalLabel = fmt.Sprintf("#%d", order.ChannelAccountID)
		return out
	}
	parts := []string{fmt.Sprintf("#%d", acc.ID)}
	if name := strings.TrimSpace(acc.AccountNo); name != "" {
		parts = append(parts, name)
	}
	if alias := strings.TrimSpace(acc.Alias); alias != "" {
		parts = append(parts, alias)
	}
	out.LocalLabel = strings.Join(parts, " ")

	profile, err := fetchStripeAccountProfile(acc.PrivateKey)
	if err != nil {
		out.StripeErr = clipRunes(err.Error(), 120)
		return out
	}
	if profile != nil {
		out.StripeID = profile.ID
		out.StripeEmail = profile.Email
		out.StripeName = profile.Name
	}
	return out
}

func refundSystemLogMessage(orderID string, acct refundAccountContext, detail string) string {
	orderID = strings.TrimSpace(orderID)
	detail = strings.TrimSpace(detail)
	parts := make([]string, 0, 6)
	if orderID != "" {
		parts = append(parts, "订单："+orderID)
	}
	if label := strings.TrimSpace(acct.LocalLabel); label != "" {
		parts = append(parts, "账号："+label)
	}
	if id := strings.TrimSpace(acct.StripeID); id != "" {
		parts = append(parts, "Stripe账号："+id)
	}
	switch {
	case strings.TrimSpace(acct.StripeEmail) != "":
		parts = append(parts, "Stripe邮箱："+strings.TrimSpace(acct.StripeEmail))
	case strings.TrimSpace(acct.StripeErr) != "":
		parts = append(parts, "Stripe邮箱：查询失败")
	case strings.TrimSpace(acct.StripeID) != "":
		parts = append(parts, "Stripe邮箱：未返回")
	}
	if name := strings.TrimSpace(acct.StripeName); name != "" {
		parts = append(parts, "Stripe商户名："+name)
	}
	if detail != "" {
		parts = append(parts, detail)
	}
	return strings.Join(parts, "；")
}

// refundSystemLogRequest 系统日志请求体：真实打 B 的字段 + 本地/官方账号快照（不发给 B）。
func refundSystemLogRequest(payload []byte, acct refundAccountContext) string {
	var body map[string]interface{}
	if err := json.Unmarshal(payload, &body); err != nil || body == nil {
		body = map[string]interface{}{}
		if len(payload) > 0 {
			body["raw"] = string(payload)
		}
	}
	if acct.AccountID > 0 {
		body["channel_account_id"] = acct.AccountID
	}
	if label := strings.TrimSpace(acct.LocalLabel); label != "" {
		body["channel_account"] = label
	}
	if acct.StripeID != "" {
		body["stripe_account_id"] = acct.StripeID
	}
	if acct.StripeEmail != "" {
		body["stripe_email"] = acct.StripeEmail
	}
	if acct.StripeName != "" {
		body["stripe_business_name"] = acct.StripeName
	}
	if acct.StripeErr != "" {
		body["stripe_account_error"] = acct.StripeErr
	}
	out, err := json.Marshal(body)
	if err != nil {
		return string(payload)
	}
	return string(out)
}
