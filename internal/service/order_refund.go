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
	ErrOrderRefundSaaSUnsupported = errors.New("saas refund not supported yet")
)

type siteBRefundResponse struct {
	Code json.RawMessage `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

// RefundOrder 管理端发起全额退款：读 B 站 config.refund_url，POST 壳包 stripe_refund。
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
	if siteBUsesSaaSCheck(siteB) {
		return nil, ErrOrderRefundSaaSUnsupported
	}

	refundPath, err := a.resolveSiteBRefundPath(siteB, operator)
	if err != nil {
		return nil, err
	}
	target := siteBPublicURL(siteB.Domain, refundPath)
	payMajor := stripeMinorToMajor(order.Amount, order.Currency)
	payAmountText := formatShopyyPayAmount(payMajor)
	payload, err := json.Marshal(map[string]interface{}{
		"invoice":            order.ID,
		"transaction_number": providerRef,
		"pay_amount":         payMajor,
	})
	if err != nil {
		return nil, err
	}

	a.appendOrderLogFromOrder(order, model.OrderLogTypeRecord, fmt.Sprintf(
		"发起退款：操作人 %s，目标 %s，pi=%s，amount=%s %s",
		firstNonEmpty(operator, "-"), target, providerRef, payAmountText, strings.ToUpper(order.Currency),
	))

	respBody, err := postSiteBJSON(target, payload)
	if err != nil {
		failMsg := "退款请求失败: " + err.Error()
		a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog, failMsg)
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionOrderRefund, target, string(payload), "",
			"订单 "+order.ID+"："+failMsg, false)
		return nil, fmt.Errorf("退款请求失败: %w", err)
	}

	var raw siteBRefundResponse
	if err := json.Unmarshal(respBody, &raw); err != nil {
		failMsg := "退款返回不是 JSON: " + truncateNotifyBody(respBody)
		a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog, failMsg)
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionOrderRefund, target, string(payload), string(respBody),
			"订单 "+order.ID+"："+failMsg, false)
		return nil, fmt.Errorf("退款返回不是 JSON")
	}
	code, _ := parseFlexibleInt(raw.Code)
	msg := strings.TrimSpace(raw.Msg)
	if msg == "" {
		msg = truncateNotifyBody(respBody)
	}

	// 壳包：code=2 退款中/成功受理；code=0 失败。
	if code != 2 {
		failMsg := "退款失败: " + msg
		a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog, failMsg)
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionOrderRefund, target, string(payload), string(respBody),
			"订单 "+order.ID+"："+failMsg, false)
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
	a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionOrderRefund, target, string(payload), string(respBody),
		"订单 "+order.ID+"："+okMsg, true)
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
	cfg, _, err := a.fetchSiteBShellConfig(siteB, firstNonEmpty(operator, "refund"))
	if err == nil {
		if path := strings.TrimSpace(cfg["refund_url"]); path != "" {
			if !strings.HasPrefix(path, "/") {
				path = "/" + path
			}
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
