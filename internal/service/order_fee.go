package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/stripe/stripe-go/v82"
	"github.com/stripe/stripe-go/v82/balancetransaction"
	"github.com/stripe/stripe-go/v82/charge"
	"github.com/stripe/stripe-go/v82/paymentintent"

	"paymentcenter/internal/model"
)

// OrderFeeDetailItem 手续费分项（对齐 Stripe fee_details / 外包详情弹窗）。
type OrderFeeDetailItem struct {
	Name     string `json:"name"`
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"` // 最小货币单位
}

type stripeFeeResult struct {
	Fee         int64
	FeeCurrency string
	DetailsJSON string
	Pending     bool
}

type siteBFeeBatchResponse struct {
	Code json.RawMessage   `json:"code"`
	Msg  string            `json:"msg"`
	List []siteBFeeListItem `json:"list"`
}

type siteBFeeListItem struct {
	PIID   string          `json:"pi_id"`
	Status string          `json:"status"`
	Msg    string          `json:"msg"`
	Data   json.RawMessage `json:"data"`
}

type siteBFeeData struct {
	Fee         json.RawMessage `json:"fee"`
	FeeDetails  string          `json:"fee_details"`
	FeeCurrency string          `json:"fee_currency"`
	PayCurrency string          `json:"pay_currency"`
}

// scheduleOrderFeeBackfill 支付成功后异步补拉 Stripe 手续费（可能 pending，带重试）。
func (a *App) scheduleOrderFeeBackfill(orderID string) {
	orderID = strings.TrimSpace(orderID)
	if orderID == "" || a == nil {
		return
	}
	go func() {
		delays := []time.Duration{2 * time.Second, 6 * time.Second, 15 * time.Second, 30 * time.Second}
		for _, wait := range delays {
			time.Sleep(wait)
			order, err := a.store.GetOrder(orderID)
			if err != nil || order == nil {
				return
			}
			if order.Fee > 0 && strings.TrimSpace(order.FeeDetails) != "" {
				return
			}
			if order.Status != model.OrderStatusPaid &&
				order.Status != model.OrderStatusRefunding &&
				order.Status != model.OrderStatusRefunded {
				return
			}
			if _, err := a.SyncOrderFee(order.ID, "system"); err != nil {
				continue
			}
			return
		}
	}()
}

// SyncOrderFeeItem 补拉手续费并返回列表行结构（管理端弹窗用）。
func (a *App) SyncOrderFeeItem(orderID, operator string) (*OrderListItem, error) {
	order, err := a.SyncOrderFee(orderID, operator)
	if err != nil {
		return nil, err
	}
	accountMap, err := a.loadOrderAccountMap([]*model.Order{order})
	if err != nil {
		accountMap = map[uint]model.ChannelAccount{}
	}
	merchantNames := map[uint]string{}
	if order.MerchantID > 0 {
		if m, err := a.store.GetMerchantByID(order.MerchantID); err == nil && m != nil {
			merchantNames[order.MerchantID] = m.Name
		}
	}
	item := toOrderListItem(order, merchantNames, accountMap)
	return &item, nil
}

// SyncOrderFee 拉取并写入订单手续费（壳包/saas 侧查 is_fee，失败则 PC 直查 Stripe）。
func (a *App) SyncOrderFee(orderID, operator string) (*model.Order, error) {
	orderID = strings.TrimSpace(orderID)
	operator = firstNonEmpty(strings.TrimSpace(operator), "system")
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
	pi := strings.TrimSpace(order.ProviderRef)
	if pi == "" || !strings.HasPrefix(pi, "pi_") {
		return nil, fmt.Errorf("订单缺少 pi_ 交易号，无法查手续费")
	}
	if order.ChannelAccountID == 0 {
		return nil, fmt.Errorf("订单未关联通道账号")
	}
	account, err := a.store.GetChannelAccountByID(order.ChannelAccountID)
	if err != nil || account == nil {
		return nil, fmt.Errorf("通道账号不存在")
	}
	sk, err := requireStripeSecretKey(account)
	if err != nil {
		return nil, err
	}

	trace := a.lookupOrderStripeFee(order, account, sk, pi, operator)
	a.logOrderFeeSystem(order, operator, trace)

	if trace.Err != nil {
		a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog, "查手续费失败("+trace.Via+"): "+trace.Err.Error())
		return nil, trace.Err
	}
	result := trace.Result
	if result == nil {
		return nil, fmt.Errorf("未获取到手续费")
	}
	if result.Pending {
		a.appendOrderLogFromOrder(order, model.OrderLogTypeRecord, "手续费尚未生成("+trace.Via+")，稍后重试")
		return order, fmt.Errorf("手续费尚未生成，请稍后重试")
	}
	if result.Fee <= 0 && strings.TrimSpace(result.DetailsJSON) == "" {
		return order, fmt.Errorf("未获取到手续费")
	}

	changed := false
	if result.Fee > 0 {
		order.Fee = result.Fee
		changed = true
	}
	if cur := strings.ToUpper(strings.TrimSpace(result.FeeCurrency)); cur != "" {
		order.FeeCurrency = cur
		changed = true
	}
	if details := strings.TrimSpace(result.DetailsJSON); details != "" {
		order.FeeDetails = details
		changed = true
	}
	if changed {
		order.UpdatedAt = time.Now().UTC()
		if err := a.store.SaveOrder(order); err != nil {
			return nil, err
		}
		a.appendOrderLogFromOrder(order, model.OrderLogTypeRecord, fmt.Sprintf(
			"已写入手续费(%s)：%s",
			trace.Via,
			formatOrderFee(order.Fee, firstNonEmpty(order.FeeCurrency, order.Currency)),
		))
	}
	return order, nil
}

type orderFeeLookupTrace struct {
	Result   *stripeFeeResult
	Via      string
	SiteB    *model.SiteB
	Target   string
	Request  string
	Response string
	Err      error
}

func (a *App) lookupOrderStripeFee(order *model.Order, account *model.ChannelAccount, sk, pi, operator string) orderFeeLookupTrace {
	operator = firstNonEmpty(strings.TrimSpace(operator), "system")
	siteB, siteErr := a.resolveOrderSiteB(order)
	if siteErr == nil && siteB != nil {
		var trace orderFeeLookupTrace
		viaLabel := ""
		if siteBUsesSaaSCheck(siteB) {
			// saas：④ /api/public/topwin-b/webhook + is_fee。
			trace = a.fetchSaaSStripeFee(siteB, account, sk, pi)
			viaLabel = "saas is_fee"
		} else {
			// 壳包：/{dir}/stripe/webhook.php + is_fee。
			trace = a.fetchSiteBStripeFee(siteB, sk, pi)
			viaLabel = "壳包is_fee"
		}
		if trace.Err == nil {
			trace.Via = viaLabel
			return trace
		}
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionOrderFee, trace.Target, trace.Request, trace.Response,
			"订单 "+order.ID+"："+viaLabel+"失败："+trace.Err.Error()+"，改走 Stripe 直查", false)
	}
	result, err := fetchStripePaymentIntentFee(sk, pi)
	req, _ := json.Marshal(map[string]string{
		"payment_intent": pi,
		"source":         "stripe_direct",
	})
	resp := ""
	if result != nil {
		var details interface{}
		if strings.TrimSpace(result.DetailsJSON) != "" {
			_ = json.Unmarshal([]byte(result.DetailsJSON), &details)
		}
		raw, _ := json.Marshal(map[string]interface{}{
			"fee":          result.Fee,
			"fee_currency": result.FeeCurrency,
			"fee_details":  details,
			"pending":      result.Pending,
		})
		resp = string(raw)
	} else if err != nil {
		resp = err.Error()
	}
	return orderFeeLookupTrace{
		Result:   result,
		Via:      "Stripe直查",
		SiteB:    siteB,
		Target:   "https://api.stripe.com/v1/payment_intents/" + pi,
		Request:  string(req),
		Response: resp,
		Err:      err,
	}
}

func (a *App) logOrderFeeSystem(order *model.Order, operator string, trace orderFeeLookupTrace) {
	msg := "订单 " + order.ID
	ok := trace.Err == nil && trace.Result != nil && !trace.Result.Pending
	switch {
	case trace.Err != nil:
		msg += "：" + trace.Via + "失败：" + trace.Err.Error()
	case trace.Result != nil && trace.Result.Pending:
		msg += "：" + trace.Via + "：手续费尚未生成"
		ok = false
	case trace.Result != nil:
		msg += "：" + trace.Via + "成功：" + formatOrderFee(trace.Result.Fee, firstNonEmpty(trace.Result.FeeCurrency, order.Currency))
	default:
		msg += "：" + trace.Via + "：无结果"
		ok = false
	}
	a.appendSiteBHTTPLog(trace.SiteB, operator, model.SystemLogActionOrderFee, trace.Target, trace.Request, trace.Response, msg, ok)
}

func (a *App) fetchSiteBStripeFee(siteB *model.SiteB, sk, pi string) orderFeeLookupTrace {
	dir := strings.Trim(strings.TrimSpace(siteB.RunDirectory), "/")
	if dir == "" {
		dir = model.SiteBDefaultRunDirectory
	}
	target := siteBPublicURL(siteB.Domain, "/"+dir+"/stripe/webhook.php")
	payload, err := json.Marshal(map[string]interface{}{
		"sk_secret":           sk,
		"is_fee":              1,
		"transaction_numbers": []string{pi},
	})
	trace := orderFeeLookupTrace{
		Via:     "壳包is_fee",
		SiteB:   siteB,
		Target:  target,
		Request: string(payload),
	}
	if err != nil {
		trace.Err = err
		return trace
	}
	respBody, err := postSiteBJSON(target, payload)
	trace.Response = string(respBody)
	if err != nil {
		trace.Err = err
		return trace
	}
	trace.Result, trace.Err = parseSiteBFeeBatchBody(respBody, "壳包")
	return trace
}

// fetchSaaSStripeFee saas ④：POST /api/public/topwin-b/webhook，is_fee=1。
func (a *App) fetchSaaSStripeFee(siteB *model.SiteB, account *model.ChannelAccount, sk, pi string) orderFeeLookupTrace {
	target := siteBPublicURL(siteB.Domain, "/api/public/topwin-b/webhook")
	token := strings.TrimSpace(siteB.SetupToken)
	body := map[string]interface{}{
		"payment_code":        a.resolveSaaSFeePaymentCode(siteB, account),
		"is_fee":              1,
		"sk_secret":           sk,
		"transaction_numbers": []string{pi},
	}
	if mode := stripeSandboxMode(sk); mode != "" {
		body["is_sandbox"] = mode
	}
	payload, err := json.Marshal(body)
	trace := orderFeeLookupTrace{
		Via:     "saas is_fee",
		SiteB:   siteB,
		Target:  target,
		Request: string(payload),
	}
	if err != nil {
		trace.Err = err
		return trace
	}
	if token == "" {
		trace.Err = fmt.Errorf("saas B 未填写接入凭证")
		return trace
	}
	respBody, err := postSiteBJSONWithToken(target, token, payload)
	trace.Response = string(respBody)
	if err != nil {
		trace.Err = err
		return trace
	}
	trace.Result, trace.Err = parseSiteBFeeBatchBody(respBody, "saas")
	return trace
}

func (a *App) resolveSaaSFeePaymentCode(siteB *model.SiteB, account *model.ChannelAccount) string {
	if account != nil {
		if channel, err := a.store.GetChannelByID(account.ChannelID); err == nil && channel != nil {
			if ident := channelPayQueryIdent(channel.Name, channel.PayCode); ident != "" {
				return ident
			}
		}
	}
	if siteB != nil && siteB.PlatformID > 0 {
		if platform, err := a.store.GetPlatformByID(siteB.PlatformID); err == nil && platform != nil {
			if code, err := a.saasPaymentCode(siteB, platform); err == nil && strings.TrimSpace(code) != "" {
				return strings.TrimSpace(code)
			}
			if fallback := strings.ToLower(strings.TrimSpace(platform.Code)); fallback != "" {
				return fallback
			}
		}
	}
	return "stripe"
}

func parseSiteBFeeBatchBody(respBody []byte, via string) (*stripeFeeResult, error) {
	var raw siteBFeeBatchResponse
	if err := json.Unmarshal(respBody, &raw); err != nil {
		return nil, fmt.Errorf("返回不是 JSON")
	}
	code, _ := parseFlexibleInt(raw.Code)
	if code != 1 || len(raw.List) == 0 {
		return nil, fmt.Errorf("%s查手续费失败: %s", via, firstNonEmpty(strings.TrimSpace(raw.Msg), truncateNotifyBody(respBody)))
	}
	item := raw.List[0]
	status := strings.ToLower(strings.TrimSpace(item.Status))
	switch status {
	case "pending":
		return &stripeFeeResult{Pending: true}, nil
	case "success":
		// ok
	default:
		return nil, fmt.Errorf("%s", firstNonEmpty(strings.TrimSpace(item.Msg), status))
	}
	if len(item.Data) == 0 || string(item.Data) == "null" {
		return nil, fmt.Errorf("%s未返回手续费 data", via)
	}
	var data siteBFeeData
	if err := json.Unmarshal(item.Data, &data); err != nil {
		return nil, fmt.Errorf("解析手续费 data 失败")
	}
	feeCurrency := strings.ToUpper(strings.TrimSpace(data.FeeCurrency))
	if feeCurrency == "" {
		feeCurrency = strings.ToUpper(strings.TrimSpace(data.PayCurrency))
	}
	feeMajor, err := parseFlexibleFloat(data.Fee)
	if err != nil {
		return nil, fmt.Errorf("解析 fee 失败")
	}
	feeMinor, err := majorAmountToStripeMinor(feeMajor, feeCurrency)
	if err != nil {
		return nil, err
	}
	return &stripeFeeResult{
		Fee:         feeMinor,
		FeeCurrency: feeCurrency,
		DetailsJSON: normalizeFeeDetailsJSON(data.FeeDetails, feeCurrency),
	}, nil
}

func fetchStripePaymentIntentFee(secretKey, piID string) (*stripeFeeResult, error) {
	secretKey = strings.TrimSpace(secretKey)
	piID = strings.TrimSpace(piID)
	if secretKey == "" || piID == "" {
		return nil, fmt.Errorf("缺少 sk 或 pi")
	}
	piClient := paymentintent.Client{B: stripe.GetBackend(stripe.APIBackend), Key: secretKey}
	pi, err := piClient.Get(piID, nil)
	if err != nil {
		return nil, err
	}
	chargeID := ""
	if pi.LatestCharge != nil {
		chargeID = strings.TrimSpace(pi.LatestCharge.ID)
	}
	if chargeID == "" {
		return nil, fmt.Errorf("交易无 charge")
	}
	chClient := charge.Client{B: stripe.GetBackend(stripe.APIBackend), Key: secretKey}
	expand := []*string{stripe.String("balance_transaction")}
	ch, err := chClient.Get(chargeID, &stripe.ChargeParams{
		Params: stripe.Params{Expand: expand},
	})
	if err != nil {
		return nil, err
	}
	if ch.BalanceTransaction == nil || strings.TrimSpace(ch.BalanceTransaction.ID) == "" {
		return &stripeFeeResult{Pending: true}, nil
	}
	bt := ch.BalanceTransaction
	if bt.Fee == 0 && len(bt.FeeDetails) == 0 && bt.ID != "" {
		// expand 可能只有 id，再拉一次完整对象。
		btClient := balancetransaction.Client{B: stripe.GetBackend(stripe.APIBackend), Key: secretKey}
		full, err := btClient.Get(bt.ID, nil)
		if err != nil {
			return nil, err
		}
		bt = full
	}
	feeCurrency := strings.ToUpper(string(bt.Currency))
	details := make([]OrderFeeDetailItem, 0, len(bt.FeeDetails))
	for _, d := range bt.FeeDetails {
		if d == nil {
			continue
		}
		details = append(details, OrderFeeDetailItem{
			Name:     firstNonEmpty(strings.TrimSpace(d.Description), strings.TrimSpace(string(d.Type))),
			Currency: strings.ToUpper(string(d.Currency)),
			Amount:   d.Amount,
		})
	}
	detailsJSON := ""
	if len(details) > 0 {
		raw, err := json.Marshal(details)
		if err == nil {
			detailsJSON = string(raw)
		}
	}
	return &stripeFeeResult{
		Fee:         bt.Fee,
		FeeCurrency: feeCurrency,
		DetailsJSON: detailsJSON,
	}, nil
}

func normalizeFeeDetailsJSON(raw, fallbackCurrency string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return ""
	}
	var asArray []map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &asArray); err != nil {
		// 可能已被二次转义。
		var asString string
		if err2 := json.Unmarshal([]byte(raw), &asString); err2 == nil {
			return normalizeFeeDetailsJSON(asString, fallbackCurrency)
		}
		return ""
	}
	out := make([]OrderFeeDetailItem, 0, len(asArray))
	for _, item := range asArray {
		name := firstNonEmpty(
			strings.TrimSpace(fmt.Sprint(item["description"])),
			strings.TrimSpace(fmt.Sprint(item["type"])),
			"Stripe fee",
		)
		if name == "<nil>" {
			name = "Stripe fee"
		}
		cur := strings.ToUpper(strings.TrimSpace(fmt.Sprint(item["currency"])))
		if cur == "" || cur == "<NIL>" {
			cur = strings.ToUpper(strings.TrimSpace(fallbackCurrency))
		}
		amount := jsonNumberToInt64(item["amount"])
		out = append(out, OrderFeeDetailItem{
			Name:     name,
			Currency: cur,
			Amount:   amount,
		})
	}
	if len(out) == 0 {
		return ""
	}
	b, err := json.Marshal(out)
	if err != nil {
		return ""
	}
	return string(b)
}

func jsonNumberToInt64(v interface{}) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	case string:
		var f float64
		if _, err := fmt.Sscanf(strings.TrimSpace(n), "%f", &f); err == nil {
			return int64(f)
		}
	}
	return 0
}

func parseFlexibleFloat(raw json.RawMessage) (float64, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, fmt.Errorf("empty")
	}
	var asFloat float64
	if err := json.Unmarshal(raw, &asFloat); err == nil {
		return asFloat, nil
	}
	var asString string
	if err := json.Unmarshal(raw, &asString); err == nil {
		asString = strings.TrimSpace(asString)
		var f float64
		if _, err := fmt.Sscanf(asString, "%f", &f); err == nil {
			return f, nil
		}
	}
	return 0, fmt.Errorf("invalid number")
}

func parseOrderFeeDetails(raw string) []OrderFeeDetailItem {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var items []OrderFeeDetailItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil
	}
	return items
}
