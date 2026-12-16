package service

import (
	"fmt"
	"strings"

	"github.com/stripe/stripe-go/v82"
	"github.com/stripe/stripe-go/v82/account"
	"github.com/stripe/stripe-go/v82/balancetransaction"
	"github.com/stripe/stripe-go/v82/charge"
	"github.com/stripe/stripe-go/v82/checkout/session"
	"github.com/stripe/stripe-go/v82/paymentintent"
)

// stripeAccountProfile 用 sk_ 调 GET /v1/account 拿到的官方账号摘要。
type stripeAccountProfile struct {
	ID    string
	Email string
	Name  string
}

// fetchStripeAccountProfile 用私钥拉取 Stripe 账号 id / email / 商户名（失败不影响主流程）。
func fetchStripeAccountProfile(secretKey string) (*stripeAccountProfile, error) {
	secretKey = strings.TrimSpace(secretKey)
	if secretKey == "" {
		return nil, fmt.Errorf("stripe secret key missing")
	}
	client := account.Client{
		B:   stripe.GetBackend(stripe.APIBackend),
		Key: secretKey,
	}
	acc, err := client.Get()
	if err != nil {
		return nil, err
	}
	if acc == nil {
		return nil, fmt.Errorf("stripe account empty")
	}
	out := &stripeAccountProfile{
		ID:    strings.TrimSpace(acc.ID),
		Email: firstNonEmpty(strings.TrimSpace(acc.Email), stripeAccountFallbackEmail(acc)),
	}
	if acc.BusinessProfile != nil {
		out.Name = strings.TrimSpace(acc.BusinessProfile.Name)
	}
	return out, nil
}

// stripeAccountFallbackEmail 主邮箱为空时，尝试支持邮箱 / 个人邮箱。
func stripeAccountFallbackEmail(acc *stripe.Account) string {
	if acc == nil {
		return ""
	}
	if acc.BusinessProfile != nil {
		if email := strings.TrimSpace(acc.BusinessProfile.SupportEmail); email != "" {
			return email
		}
	}
	if acc.Individual != nil {
		if email := strings.TrimSpace(acc.Individual.Email); email != "" {
			return email
		}
	}
	return ""
}

// 本文件是路1遗留：支付中心用 SK 直连创建 Stripe Checkout、再查手续费。
// createStripeCheckoutSession 已无调用方（建单改走 B 站 hop）。
// fetchStripeCheckoutFee 只被 gateway_webhook.go 的路1回调用。

// stripeCheckoutInput Stripe Checkout 输入参数。
type stripeCheckoutInput struct {
	SecretKey     string
	OrderID       string
	MerchantOrder string
	Amount        int64
	Currency      string
	Subject       string
	ResultURL     string
	CancelURL     string
}

// stripeCheckoutResult Stripe Checkout 输出结果。
type stripeCheckoutResult struct {
	SessionID   string
	CheckoutURL string
}

// createStripeCheckoutSession 路1遗留：支付中心直连创建 Checkout 会话。现已无调用。
func createStripeCheckoutSession(in stripeCheckoutInput) (*stripeCheckoutResult, error) {
	secretKey := strings.TrimSpace(in.SecretKey)
	if secretKey == "" {
		return nil, fmt.Errorf("stripe secret key missing")
	}
	if in.Amount <= 0 {
		return nil, fmt.Errorf("amount must be positive")
	}
	currency := strings.ToLower(strings.TrimSpace(in.Currency))
	if currency == "" {
		return nil, fmt.Errorf("currency required")
	}
	subject := strings.TrimSpace(in.Subject)
	if subject == "" {
		subject = "Order " + in.MerchantOrder
	}
	resultURL := strings.TrimSpace(in.ResultURL)
	if resultURL == "" {
		return nil, fmt.Errorf("result_url required")
	}
	cancelURL := strings.TrimSpace(in.CancelURL)
	if cancelURL == "" {
		return nil, fmt.Errorf("cancel_url required")
	}

	stripe.Key = secretKey
	params := &stripe.CheckoutSessionParams{
		Mode:              stripe.String(string(stripe.CheckoutSessionModePayment)),
		ClientReferenceID: stripe.String(in.OrderID),
		SuccessURL:        stripe.String(resultURL),
		CancelURL:         stripe.String(cancelURL),
		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{
				Quantity: stripe.Int64(1),
				PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
					Currency:   stripe.String(currency),
					UnitAmount: stripe.Int64(in.Amount),
					ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
						Name: stripe.String(subject),
					},
				},
			},
		},
		Metadata: map[string]string{
			"order_id":       in.OrderID,
			"merchant_order": in.MerchantOrder,
		},
	}
	sess, err := session.New(params)
	if err != nil {
		return nil, err
	}
	return &stripeCheckoutResult{
		SessionID:   sess.ID,
		CheckoutURL: sess.URL,
	}, nil
}

// fetchStripeCheckoutFee 路1遗留：Checkout Session → PaymentIntent → Charge 读手续费。
func fetchStripeCheckoutFee(secretKey, sessionID string) (int64, error) {
	secretKey = strings.TrimSpace(secretKey)
	sessionID = strings.TrimSpace(sessionID)
	if secretKey == "" {
		return 0, fmt.Errorf("stripe secret key missing")
	}
	if sessionID == "" {
		return 0, fmt.Errorf("checkout session id missing")
	}

	stripe.Key = secretKey

	sessParams := &stripe.CheckoutSessionParams{}
	sessParams.AddExpand("payment_intent")
	sess, err := session.Get(sessionID, sessParams)
	if err != nil {
		return 0, err
	}
	if sess.PaymentIntent == nil || strings.TrimSpace(sess.PaymentIntent.ID) == "" {
		return 0, fmt.Errorf("checkout session missing payment_intent")
	}

	piParams := &stripe.PaymentIntentParams{}
	piParams.AddExpand("latest_charge.balance_transaction")
	pi, err := paymentintent.Get(sess.PaymentIntent.ID, piParams)
	if err != nil {
		return 0, err
	}
	if pi.LatestCharge == nil || strings.TrimSpace(pi.LatestCharge.ID) == "" {
		return 0, fmt.Errorf("payment_intent missing latest_charge")
	}

	fee := feeFromBalanceTransaction(pi.LatestCharge.BalanceTransaction)
	if fee > 0 {
		return fee, nil
	}

	// Charge 上可能只有 balance_transaction ID，再单独取一次。
	chParams := &stripe.ChargeParams{}
	chParams.AddExpand("balance_transaction")
	ch, err := charge.Get(pi.LatestCharge.ID, chParams)
	if err != nil {
		return 0, err
	}
	fee = feeFromBalanceTransaction(ch.BalanceTransaction)
	if fee > 0 {
		return fee, nil
	}
	if ch.BalanceTransaction == nil || strings.TrimSpace(ch.BalanceTransaction.ID) == "" {
		return 0, fmt.Errorf("stripe fee not available yet")
	}

	bt, err := balancetransaction.Get(ch.BalanceTransaction.ID, nil)
	if err != nil {
		return 0, err
	}
	fee = feeFromBalanceTransaction(bt)
	if fee <= 0 {
		return 0, fmt.Errorf("stripe fee not available yet")
	}
	return fee, nil
}

// feeFromBalanceTransaction 读取已展开的 balance_transaction.fee。
func feeFromBalanceTransaction(bt *stripe.BalanceTransaction) int64 {
	if bt == nil {
		return 0
	}
	return bt.Fee
}
