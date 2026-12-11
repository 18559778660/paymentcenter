package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"net/url"
	"strconv"
	"strings"
)

var ErrGatewayParamInvalid = errors.New("gateway param invalid")

// gatewayPayPayload A 站支付入参。Shopyy 包在 order 字符串里；saas 订单字段直接在 body 顶层。
type gatewayPayPayload struct {
	OrderNumber     string              `json:"orderNumber"`
	Currency        string              `json:"currency"`
	Amount          json.RawMessage     `json:"amount"`
	ReturnURL       string              `json:"return_url"`
	AsynURL         string              `json:"asyn_url"`
	CancelURL       string              `json:"cancel_url"`
	ResultURL       string              `json:"result_url"`
	Domain          string              `json:"domain"`
	OrderTime       string              `json:"order_time"`
	Email           string              `json:"email"`
	CustomerIp      string              `json:"customerIp"`
	BillingName     string              `json:"billing_name"`
	ShippingName    string              `json:"shipping_name"`
	BillingAddress  string              `json:"billing_address"`
	ShippingAddress string              `json:"shipping_address"`
	FrameType       string              `json:"frame_type"`
	SiteMode        string              `json:"site_mode"`
	OrderDetails    gatewayOrderDetails `json:"order_details"`
	OrderGoods      []gatewayOrderGoods `json:"order_goods"`
}

type gatewayOrderDetails struct {
	BillingFirstname      string `json:"billing_firstname"`
	BillingLastname       string `json:"billing_lastname"`
	BillingStreetAddress  string `json:"billing_street_address"`
	BillingSuburb         string `json:"billing_suburb"`
	BillingCity           string `json:"billing_city"`
	BillingRegion         string `json:"billing_region"`
	BillingPostcode       string `json:"billing_postcode"`
	BillingCountry        string `json:"billing_country"`
	BillingTelephone      string `json:"billing_telephone"`
	BillingEmail          string `json:"billing_email"`
	ShippingFirstname     string `json:"shipping_firstname"`
	ShippingLastname      string `json:"shipping_lastname"`
	ShippingStreetAddress string `json:"shipping_street_address"`
	ShippingSuburb        string `json:"shipping_suburb"`
	ShippingCity          string `json:"shipping_city"`
	ShippingRegion        string `json:"shipping_region"`
	ShippingPostcode      string `json:"shipping_postcode"`
	ShippingCountry       string `json:"shipping_country"`
	ShippingTelephone     string `json:"shipping_telephone"`
	ShippingEmail         string `json:"shipping_email"`
	ClientIP              string `json:"client_ip"`
}

type gatewayOrderGoods struct {
	SKU   string          `json:"sku"`
	Name  string          `json:"name"`
	Image string          `json:"image"`
	Total json.RawMessage `json:"total"`
	Price json.RawMessage `json:"price"`
	Qty   json.RawMessage `json:"qty"`
	Link  string          `json:"link"`
}

// orderGoodsSnapshot 落库商品快照结构。
type orderGoodsSnapshot struct {
	SKU   string `json:"sku"`
	Name  string `json:"name"`
	Image string `json:"image,omitempty"`
	Total string `json:"total"`
	Price string `json:"price"`
	Qty   int    `json:"qty"`
	Link  string `json:"link,omitempty"`
}

// stripeZeroDecimalCurrencies Stripe 零小数币种，主单位即最小单位。
var stripeZeroDecimalCurrencies = map[string]struct{}{
	"bif": {}, "clp": {}, "djf": {}, "gnf": {}, "jpy": {}, "kmf": {},
	"krw": {}, "mga": {}, "pyg": {}, "rwf": {}, "ugx": {}, "vnd": {},
	"vuv": {}, "xaf": {}, "xof": {}, "xpf": {},
}

// stripeThreeDecimalCurrencies Stripe 三位小数币种。
var stripeThreeDecimalCurrencies = map[string]struct{}{
	"bhd": {}, "jod": {}, "kwd": {}, "omr": {}, "tnd": {},
}

// NormalizeGatewayPayRequest 解析 A 站入参并映射为内部订单字段。
// 支持 JSON、saas 扁平 JSON、以及 multipart/form-data 或 x-www-form-urlencoded。
func NormalizeGatewayPayRequest(payload []byte, contentType string) (GatewayPayRequest, error) {
	if len(payload) == 0 {
		return GatewayPayRequest{}, fmt.Errorf("%w: empty body", ErrGatewayParamInvalid)
	}
	raw, err := parseGatewayPayPayload(DecodeGatewayPayBody(contentType, payload))
	if err != nil {
		return GatewayPayRequest{}, fmt.Errorf("%w: %v", ErrGatewayParamInvalid, err)
	}

	req := GatewayPayRequest{
		MerchantOrder: strings.TrimSpace(raw.OrderNumber),
		MerchantSite:  strings.TrimSpace(raw.Domain),
		Currency:      raw.Currency,
		ReturnURL:     strings.TrimSpace(raw.ReturnURL),
		NotifyURL:     strings.TrimSpace(raw.AsynURL),
		CancelURL:     strings.TrimSpace(raw.CancelURL),
		ResultURL:     strings.TrimSpace(raw.ResultURL),
		SiteMode:      strings.TrimSpace(raw.SiteMode),
		OrderDetails:  raw.OrderDetails,
	}
	if len(raw.OrderGoods) > 0 {
		req.Subject = strings.TrimSpace(raw.OrderGoods[0].Name)
	}
	fillGatewayCustomerSnapshot(&req, raw)

	amountMajor, err := parseGatewayAmountMajor(raw.Amount)
	if err != nil {
		return GatewayPayRequest{}, fmt.Errorf("%w: %v", ErrGatewayParamInvalid, err)
	}
	payAmount := formatShopyyPayAmount(amountMajor)
	payCurrency := strings.ToUpper(strings.TrimSpace(raw.Currency))
	req.ShopyyVerify = ShopyyNotifyVerifySnapshot{
		OrderNumber:  req.MerchantOrder,
		PayUSDAmount: payAmount,
		PayCurrency:  payCurrency,
		PayAmount:    payAmount,
		OrderTime:    strings.TrimSpace(raw.OrderTime),
		Domain:       req.MerchantSite,
		Email:        firstNonEmpty(req.CustomerEmail, strings.TrimSpace(raw.Email)),
		CustomerIP:   firstNonEmpty(req.CustomerIP, strings.TrimSpace(raw.CustomerIp)),
	}
	req.Amount, err = majorAmountToStripeMinor(amountMajor, req.Currency)
	if err != nil {
		return GatewayPayRequest{}, fmt.Errorf("%w: %v", ErrGatewayParamInvalid, err)
	}
	if err := validateGatewayPayRequest(req); err != nil {
		return GatewayPayRequest{}, err
	}
	return req, nil
}

// fillGatewayCustomerSnapshot 从 Shopyy 报文提取详情用客户/地址/商品快照。
func fillGatewayCustomerSnapshot(req *GatewayPayRequest, raw gatewayPayPayload) {
	d := raw.OrderDetails
	req.CustomerName = firstNonEmpty(
		strings.TrimSpace(raw.BillingName),
		joinPersonName(d.BillingFirstname, d.BillingLastname),
		strings.TrimSpace(raw.ShippingName),
		joinPersonName(d.ShippingFirstname, d.ShippingLastname),
	)
	req.CustomerEmail = firstNonEmpty(
		strings.TrimSpace(raw.Email),
		strings.TrimSpace(d.BillingEmail),
		strings.TrimSpace(d.ShippingEmail),
	)
	req.CustomerPhone = firstNonEmpty(
		strings.TrimSpace(d.BillingTelephone),
		strings.TrimSpace(d.ShippingTelephone),
	)
	req.CustomerIP = firstNonEmpty(
		strings.TrimSpace(raw.CustomerIp),
		strings.TrimSpace(d.ClientIP),
	)

	req.BillCountry = strings.TrimSpace(d.BillingCountry)
	req.BillState = strings.TrimSpace(d.BillingRegion)
	req.BillCity = strings.TrimSpace(d.BillingCity)
	req.BillZip = strings.TrimSpace(d.BillingPostcode)
	req.BillAddress = firstNonEmpty(
		strings.TrimSpace(d.BillingStreetAddress),
		strings.TrimSpace(raw.BillingAddress),
	)

	req.ShipCountry = strings.TrimSpace(d.ShippingCountry)
	req.ShipState = strings.TrimSpace(d.ShippingRegion)
	req.ShipCity = strings.TrimSpace(d.ShippingCity)
	req.ShipZip = strings.TrimSpace(d.ShippingPostcode)
	req.ShipAddress = firstNonEmpty(
		strings.TrimSpace(d.ShippingStreetAddress),
		strings.TrimSpace(raw.ShippingAddress),
	)

	if len(raw.OrderGoods) == 0 {
		return
	}
	items := make([]orderGoodsSnapshot, 0, len(raw.OrderGoods))
	for _, g := range raw.OrderGoods {
		items = append(items, orderGoodsSnapshot{
			SKU:   strings.TrimSpace(g.SKU),
			Name:  strings.TrimSpace(g.Name),
			Image: strings.TrimSpace(g.Image),
			Total: rawMessageToTrimmedString(g.Total),
			Price: rawMessageToTrimmedString(g.Price),
			Qty:   rawMessageToInt(g.Qty),
			Link:  strings.TrimSpace(g.Link),
		})
	}
	if b, err := json.Marshal(items); err == nil {
		req.OrderGoods = string(b)
	}
}

func joinPersonName(first, last string) string {
	first = strings.TrimSpace(first)
	last = strings.TrimSpace(last)
	switch {
	case first != "" && last != "":
		return first + " " + last
	case first != "":
		return first
	default:
		return last
	}
}

func rawMessageToTrimmedString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var asString string
	if err := json.Unmarshal(raw, &asString); err == nil {
		return strings.TrimSpace(asString)
	}
	var asNumber json.Number
	if err := json.Unmarshal(raw, &asNumber); err == nil {
		return strings.TrimSpace(asNumber.String())
	}
	return strings.Trim(string(raw), `"`)
}

func rawMessageToInt(raw json.RawMessage) int {
	s := rawMessageToTrimmedString(raw)
	if s == "" {
		return 0
	}
	if v, err := strconv.Atoi(s); err == nil {
		return v
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int(math.Round(f))
	}
	return 0
}

// parseGatewayPayPayload 解析 A 站支付 body。
// Shopyy：{"order":"{...json 字符串...}"}，order 也可以是对象。
// saas：没有 order 包装，订单字段直接在根上（查 A 站框架之前先按结构识别）。
func parseGatewayPayPayload(payload []byte) (gatewayPayPayload, error) {
	var wrapper struct {
		Order json.RawMessage `json:"order"`
	}
	if err := json.Unmarshal(payload, &wrapper); err != nil {
		return gatewayPayPayload{}, err
	}
	orderJSON := bytes.TrimSpace(wrapper.Order)
	if len(orderJSON) == 0 || string(orderJSON) == "null" {
		return parseFlatGatewayPayPayload(payload)
	}
	if orderJSON[0] == '"' {
		var asString string
		if err := json.Unmarshal(orderJSON, &asString); err != nil {
			return gatewayPayPayload{}, err
		}
		asString = strings.TrimSpace(asString)
		if asString == "" {
			return gatewayPayPayload{}, errors.New("missing order")
		}
		orderJSON = []byte(asString)
	}
	var raw gatewayPayPayload
	if err := json.Unmarshal(orderJSON, &raw); err != nil {
		return gatewayPayPayload{}, err
	}
	return raw, nil
}

func parseFlatGatewayPayPayload(payload []byte) (gatewayPayPayload, error) {
	var raw gatewayPayPayload
	if err := json.Unmarshal(payload, &raw); err != nil {
		return gatewayPayPayload{}, err
	}
	if strings.TrimSpace(raw.OrderNumber) == "" {
		return gatewayPayPayload{}, errors.New("missing order")
	}
	return raw, nil
}

// DecodeGatewayPayBody 把表单体转成 JSON；已经是 JSON 则原样返回。
func DecodeGatewayPayBody(contentType string, payload []byte) []byte {
	fields, ok := parseGatewayFormFields(contentType, payload)
	if !ok && looksLikeMultipart(payload) {
		fields, ok = parseGatewayFormFields("", payload)
	}
	if !ok {
		return payload
	}
	encoded := gatewayFormFieldsJSON(fields)
	if len(encoded) == 0 {
		return payload
	}
	return encoded
}

// FormatGatewayPayBodyForLog 把建单请求整理成可读 JSON，方便后台对照字段。
func FormatGatewayPayBodyForLog(contentType string, payload []byte) string {
	decoded := bytes.TrimSpace(DecodeGatewayPayBody(contentType, payload))
	if len(decoded) == 0 {
		return ""
	}
	var pretty bytes.Buffer
	if json.Indent(&pretty, decoded, "", "  ") == nil {
		return pretty.String()
	}
	return string(decoded)
}

func parseGatewayFormFields(contentType string, payload []byte) (map[string]string, bool) {
	mediaType, params, err := mime.ParseMediaType(strings.TrimSpace(contentType))
	if err != nil || mediaType == "" {
		if looksLikeMultipart(payload) {
			mediaType = "multipart/form-data"
			params = map[string]string{"boundary": peekMultipartBoundary(payload)}
		} else {
			return nil, false
		}
	}
	if strings.HasPrefix(mediaType, "multipart/") {
		boundary := strings.TrimSpace(params["boundary"])
		if boundary == "" {
			boundary = peekMultipartBoundary(payload)
		}
		if boundary == "" {
			return nil, false
		}
		reader := multipart.NewReader(bytes.NewReader(payload), boundary)
		out := make(map[string]string)
		for {
			part, err := reader.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, false
			}
			name := strings.TrimSpace(part.FormName())
			body, readErr := io.ReadAll(part)
			_ = part.Close()
			if name == "" {
				continue
			}
			if readErr != nil {
				return nil, false
			}
			out[name] = strings.TrimSpace(string(body))
		}
		return out, len(out) > 0
	}
	if mediaType == "application/x-www-form-urlencoded" {
		values, err := url.ParseQuery(string(payload))
		if err != nil {
			return nil, false
		}
		out := make(map[string]string, len(values))
		for key, vs := range values {
			if len(vs) == 0 {
				continue
			}
			out[key] = strings.TrimSpace(vs[0])
		}
		return out, len(out) > 0
	}
	return nil, false
}

func looksLikeMultipart(payload []byte) bool {
	trimmed := bytes.TrimSpace(payload)
	return bytes.HasPrefix(trimmed, []byte("--")) && bytes.Contains(trimmed, []byte("Content-Disposition: form-data"))
}

func peekMultipartBoundary(payload []byte) string {
	trimmed := bytes.TrimSpace(payload)
	if !bytes.HasPrefix(trimmed, []byte("--")) {
		return ""
	}
	line, _, _ := bytes.Cut(trimmed, []byte("\n"))
	line = bytes.TrimSpace(bytes.TrimPrefix(line, []byte("--")))
	line = bytes.TrimSuffix(line, []byte("\r"))
	return string(bytes.TrimSpace(line))
}

func gatewayFormFieldsJSON(fields map[string]string) []byte {
	if len(fields) == 0 {
		return nil
	}
	out := make(map[string]interface{}, len(fields))
	for key, value := range fields {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" && ((strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}")) ||
			(strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]"))) {
			var raw json.RawMessage
			if json.Unmarshal([]byte(trimmed), &raw) == nil {
				out[key] = raw
				continue
			}
		}
		out[key] = value
	}
	body, err := json.Marshal(out)
	if err != nil {
		return nil
	}
	return body
}

// majorAmountToStripeMinor A 站主货币单位转 Stripe 最小单位。
// Shopyy 文档约定 amount 为 decimal、保留两位小数（如 EUR 1.00）；
// 换算倍数按 Stripe 对各 currency 的规则，不是一律 ×100。
func majorAmountToStripeMinor(amount float64, currency string) (int64, error) {
	if amount <= 0 {
		return 0, errors.New("invalid amount")
	}
	currency = strings.ToLower(strings.TrimSpace(currency))
	if currency == "" {
		return 0, errors.New("missing currency")
	}
	if _, ok := stripeZeroDecimalCurrencies[currency]; ok {
		return int64(math.Round(amount)), nil
	}
	multiplier := 100.0
	if _, ok := stripeThreeDecimalCurrencies[currency]; ok {
		multiplier = 1000.0
	}
	minor := math.Round(amount * multiplier)
	if minor <= 0 {
		return 0, errors.New("invalid amount")
	}
	return int64(minor), nil
}

// validateGatewayPayRequest 验证网关支付入参。
func validateGatewayPayRequest(req GatewayPayRequest) error {
	if strings.TrimSpace(req.MerchantOrder) == "" {
		return fmt.Errorf("%w: missing orderNumber", ErrGatewayParamInvalid)
	}
	if strings.TrimSpace(req.MerchantSite) == "" {
		return fmt.Errorf("%w: missing domain", ErrGatewayParamInvalid)
	}
	if req.Amount <= 0 {
		return fmt.Errorf("%w: invalid amount", ErrGatewayParamInvalid)
	}
	if strings.TrimSpace(req.Currency) == "" {
		return fmt.Errorf("%w: missing currency", ErrGatewayParamInvalid)
	}
	if strings.TrimSpace(req.ReturnURL) == "" {
		return fmt.Errorf("%w: missing return_url", ErrGatewayParamInvalid)
	}
	if strings.TrimSpace(req.NotifyURL) == "" {
		return fmt.Errorf("%w: missing asyn_url", ErrGatewayParamInvalid)
	}
	if strings.TrimSpace(req.ResultURL) == "" {
		return fmt.Errorf("%w: missing result_url", ErrGatewayParamInvalid)
	}
	if strings.TrimSpace(req.CancelURL) == "" {
		return fmt.Errorf("%w: missing cancel_url", ErrGatewayParamInvalid)
	}
	return nil
}

// parseGatewayAmountMajor 解析网关支付金额。
func parseGatewayAmountMajor(raw json.RawMessage) (float64, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, errors.New("missing amount")
	}
	var asInt int64
	if err := json.Unmarshal(raw, &asInt); err == nil {
		return float64(asInt), nil
	}
	var asFloat float64
	if err := json.Unmarshal(raw, &asFloat); err == nil {
		return asFloat, nil
	}
	var asString string
	if err := json.Unmarshal(raw, &asString); err == nil {
		asString = strings.TrimSpace(asString)
		if asString == "" {
			return 0, errors.New("missing amount")
		}
		v, err := strconv.ParseFloat(asString, 64)
		if err != nil {
			return 0, errors.New("invalid amount")
		}
		return v, nil
	}
	return 0, errors.New("invalid amount")
}
