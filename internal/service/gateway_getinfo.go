package service

import (
	"fmt"
	"strings"

	"paymentcenter/internal/model"
)

// SiteBGetInfo B 站 hop 后反查订单。正文与 get_order 解码后相同。
func (a *App) SiteBGetInfo(token, invoice string) (map[string]interface{}, error) {
	token = strings.TrimSpace(token)
	invoice = strings.TrimSpace(invoice)
	if token == "" {
		return nil, fmt.Errorf("%w: 缺少 api-token", ErrGatewaySiteBTokenInvalid)
	}

	orderID := invoice
	if orderID == "" {
		orderID = siteBAccessTokenOrderID(token)
	}
	if orderID == "" {
		return nil, fmt.Errorf("%w: 缺少 sys_order_id", ErrGatewaySiteBOrderInvalid)
	}
	if !a.verifySiteBAccessToken(orderID, token) {
		return nil, ErrGatewaySiteBTokenInvalid
	}

	order, err := a.store.GetOrder(orderID)
	if err != nil {
		if isNotFound(err) {
			return nil, fmt.Errorf("%w: 订单不存在", ErrGatewaySiteBOrderInvalid)
		}
		return nil, err
	}

	account, err := a.store.GetChannelAccountByID(order.ChannelAccountID)
	if err != nil {
		if isNotFound(err) {
			return nil, fmt.Errorf("%w: 通道账号不存在", ErrGatewaySiteBOrderInvalid)
		}
		return nil, err
	}
	sk, err := requireStripeSecretKey(account)
	if err != nil {
		return nil, err
	}
	wb, err := requireStripeWebhookSecret(account)
	if err != nil {
		return nil, err
	}

	return a.buildSiteBOrderInfo(account, order, gatewayPayRequestFromOrder(order), sk, wb)
}

func gatewayPayRequestFromOrder(order *model.Order) GatewayPayRequest {
	if order == nil {
		return GatewayPayRequest{}
	}
	return GatewayPayRequest{
		MerchantOrder: order.MerchantOrder,
		MerchantSite:  order.MerchantSite,
		Amount:        order.Amount,
		Currency:      order.Currency,
		ReturnURL:     order.ReturnURL,
		NotifyURL:     order.NotifyURL,
		CancelURL:     order.CancelURL,
		ResultURL:     order.ResultURL,
		CustomerName:  order.CustomerName,
		CustomerEmail: order.CustomerEmail,
		CustomerPhone: order.CustomerPhone,
		CustomerIP:    order.CustomerIP,
		BillCountry:   order.BillCountry,
		BillState:     order.BillState,
		BillCity:      order.BillCity,
		BillZip:       order.BillZip,
		BillAddress:   order.BillAddress,
		ShipCountry:   order.ShipCountry,
		ShipState:     order.ShipState,
		ShipCity:      order.ShipCity,
		ShipZip:       order.ShipZip,
		ShipAddress:   order.ShipAddress,
		OrderGoods:    order.OrderGoods,
		OrderDetails: gatewayOrderDetails{
			BillingFirstname:      order.CustomerName,
			BillingStreetAddress:  order.BillAddress,
			BillingCity:           order.BillCity,
			BillingRegion:         order.BillState,
			BillingPostcode:       order.BillZip,
			BillingCountry:        order.BillCountry,
			BillingTelephone:      order.CustomerPhone,
			BillingEmail:          order.CustomerEmail,
			ShippingStreetAddress: order.ShipAddress,
			ShippingCity:          order.ShipCity,
			ShippingRegion:        order.ShipState,
			ShippingPostcode:      order.ShipZip,
			ShippingCountry:       order.ShipCountry,
			ShippingTelephone:     order.CustomerPhone,
			ShippingEmail:         order.CustomerEmail,
			ClientIP:              order.CustomerIP,
		},
	}
}

func siteBStatusFromOrder(order *model.Order) int {
	if order == nil {
		return siteBOrderStatusPaying
	}
	switch order.Status {
	case model.OrderStatusPaid:
		return siteBOrderStatusPaid
	case model.OrderStatusRefunded:
		return siteBOrderStatusRefund
	case model.OrderStatusRefunding:
		return siteBOrderStatusPartial
	case model.OrderStatusFailed:
		return siteBOrderStatusFailed
	case model.OrderStatusCancelled:
		return siteBOrderStatusCancel
	default:
		return siteBOrderStatusPaying
	}
}
