package controller

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"paymentcenter/internal/service"
	"paymentcenter/internal/util/response"
)

// GatewayController A 站对接网关入口（无需登录）。
type GatewayController struct {
	app *service.App
}

// NewGatewayController 创建网关控制器。
func NewGatewayController(app *service.App) *GatewayController {
	return &GatewayController{app: app}
}

// Access A 站探活。通过 channel 或 group 参数识别路由，当前仅返回可达状态。
func (g *GatewayController) Access(c *gin.Context) {
	data := map[string]interface{}{
		"channel": c.Query("channel"),
		"group":   c.Query("group"),
		"status":  "ready",
	}
	response.SuccessMsg(c, data, "gateway ready")
}

// Pay A 站发起支付。URL 带 channel 或 group，Body 传 Shopyy 订单参数，Header 传 Api-Token。
func (g *GatewayController) Pay(c *gin.Context) {
	payload, err := io.ReadAll(c.Request.Body)
	target := c.Request.URL.RequestURI()
	contentType := c.GetHeader("Content-Type")
	hasAPIToken := strings.TrimSpace(c.GetHeader("Api-Token")) != ""
	if err != nil {
		reason := "读取请求失败"
		g.app.AppendGatewayPayLog(target, payload, contentType, c.Request.Header, shopyyPayFailJSON(reason), reason, false, hasAPIToken)
		response.ShopyyPayFail(c, reason)
		return
	}
	req, err := service.NormalizeGatewayPayRequest(payload, contentType)
	if err != nil {
		reason := "参数错误"
		if !errors.Is(err, service.ErrGatewayParamInvalid) {
			reason = err.Error()
		}
		g.app.AppendGatewayPayLog(target, payload, contentType, c.Request.Header, shopyyPayFailJSON(reason), err.Error(), false, hasAPIToken)
		response.ShopyyPayFail(c, reason)
		return
	}
	secretKey := c.GetHeader("Api-Token")
	res, err := g.app.GatewayPay(req, service.GatewayPayQuery{
		Channel: c.Query("channel"),
		Group:   c.Query("group"),
	}, secretKey)
	if err != nil {
		reason := shopyyPayErrorReason(err)
		g.app.AppendGatewayPayLog(target, payload, contentType, c.Request.Header, shopyyPayFailJSON(reason), reason, false, hasAPIToken)
		writeShopyyPayError(c, err)
		return
	}
	g.app.AppendGatewayPayLog(
		target,
		payload,
		contentType,
		c.Request.Header,
		shopyyPaySuccessJSON(res.CheckoutURL, res.PayCode, res.PayHTMLType),
		"建单成功",
		true,
		hasAPIToken,
	)
	response.ShopyyPaySuccess(c, res.CheckoutURL, res.PayCode, res.PayHTMLType)
}

// GetInfo B 站 hop 后反查订单，返回与 get_order 相同的 JSON。
func (g *GatewayController) GetInfo(c *gin.Context) {
	token := firstNonEmptyHeader(c, "Api-Token", "api-token")
	invoice := firstNonEmpty(
		c.Query("invoice"),
		c.Query("InvoiceNumber"),
		c.PostForm("InvoiceNumber"),
		c.PostForm("invoice"),
		c.PostForm("sys_order_id"),
	)
	info, err := g.app.SiteBGetInfo(token, invoice)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"error": 1, "msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, info)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// OrderStatusUpdate B 站壳包回写支付状态。路径必须是 /api/gateway/orderStatusUpdate。
func (g *GatewayController) OrderStatusUpdate(c *gin.Context) {
	token := firstNonEmptyHeader(c, "Api-Token", "api-token")
	orderJSON := strings.TrimSpace(c.PostForm("order"))
	if orderJSON == "" {
		payload, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "读取请求失败"})
			return
		}
		orderJSON = parseSiteBOrderJSON(payload)
	}
	res, err := g.app.SiteBOrderStatusUpdate(token, orderJSON)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code":          1,
		"msg":           "ok",
		"redirect_next": res.RedirectNext,
		"status":        res.Status,
	})
}

// StripeWebhook 路1遗留：接收 Stripe 打到支付中心的 webhook。
// 路2 付款结果由 B 站调 OrderStatusUpdate，不会再走这里。
func (g *GatewayController) StripeWebhook(c *gin.Context) {
	payload, err := io.ReadAll(c.Request.Body)
	if err != nil {
		response.Fail(c, "读取请求失败")
		return
	}
	signature := c.GetHeader("Stripe-Signature")
	if err := g.app.HandleStripeWebhook(payload, signature); err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.SuccessMsg(c, nil, "ok")
}

func writeShopyyPayError(c *gin.Context, err error) {
	response.ShopyyPayFail(c, shopyyPayErrorReason(err))
}

func shopyyPayErrorReason(err error) string {
	switch {
	case errors.Is(err, service.ErrGatewayMerchantInvalid):
		return "商户密钥无效"
	case errors.Is(err, service.ErrGatewaySiteInvalid):
		return "A站未审核或不属于该商户"
	case errors.Is(err, service.ErrGatewayRouteInvalid):
		return "网关路由无效，请检查 channel 或 group 参数"
	case errors.Is(err, service.ErrGatewayChannelDisabled):
		return "通道已禁用"
	case errors.Is(err, service.ErrGatewayAccountUnavailable):
		return "暂无可用通道账号"
	case errors.Is(err, service.ErrGatewayAccountStripeKeyMissing):
		return "通道账号未配置 Stripe 私钥"
	case errors.Is(err, service.ErrGatewayAccountWebhookSecretMissing):
		return "通道账号未配置 Webhook 密钥"
	case errors.Is(err, service.ErrGatewayPlatformUnsupported):
		return "当前仅支持 Stripe 直连" // 路1遗留文案，现实际为 Stripe 经 B 站中转
	case errors.Is(err, service.ErrGatewayStripeFailed):
		return err.Error()
	case errors.Is(err, service.ErrGatewaySiteBFailed):
		return err.Error()
	case errors.Is(err, service.ErrGatewayAmountIntercepted):
		return "金额超过限制，已拦截"
	case errors.Is(err, service.ErrGatewayDailyLimitReached):
		return dailyLimitFailMessage(err)
	case errors.Is(err, service.ErrGatewaySuccessLimitReached):
		return successLimitFailMessage(err)
	case errors.Is(err, service.ErrGatewayAccessDenied):
		return accessDeniedFailMessage(err)
	case errors.Is(err, service.ErrGatewayBrandWordDenied):
		return brandWordFailMessage(err)
	default:
		return err.Error()
	}
}

func shopyyPayFailJSON(reason string) string {
	if strings.TrimSpace(reason) == "" {
		reason = "Failed"
	}
	b, _ := json.Marshal(response.ShopyyPayBody{
		ErrorCode: response.ShopyyErrorCodeFail,
		Reason:    reason,
	})
	return string(b)
}

func shopyyPaySuccessJSON(checkoutURL string, payCode, payHTMLType int64) string {
	if payCode == 0 {
		payCode = response.ShopyyDataCodeSuccess
	}
	if payHTMLType == 0 {
		payHTMLType = response.ShopyyPayHTMLType
	}
	b, _ := json.Marshal(response.ShopyyPayBody{
		ErrorCode: response.ShopyyErrorCodeSuccess,
		Reason:    "Success",
		Data: &response.ShopyyPayData{
			Code:        response.ShopyyDataCodeSuccess,
			PayCode:     payCode,
			PayHTMLType: payHTMLType,
			PaySkipURL:  checkoutURL,
			Version:     response.ShopyyVersion,
		},
	})
	return string(b)
}

func dailyLimitFailMessage(err error) string {
	msg := err.Error()
	_, after, ok := strings.Cut(msg, ": ")
	after = strings.TrimSpace(after)
	if strings.Contains(msg, "日限单数") {
		if ok && after != "" {
			return "已达到当日" + after
		}
		return "已达到当日通道日限单数"
	}
	if strings.Contains(msg, "日限金额") {
		if ok && after != "" {
			return "已达到当日" + after
		}
		return "已达到当日通道日限金额"
	}
	return "已达到当日通道限额"
}

func accessDeniedFailMessage(err error) string {
	msg := err.Error()
	_, after, ok := strings.Cut(msg, ": ")
	after = strings.TrimSpace(after)
	if ok && after != "" {
		return after
	}
	return "当前货币或国家不被支持"
}

func brandWordFailMessage(err error) string {
	msg := err.Error()
	_, after, ok := strings.Cut(msg, ": ")
	after = strings.TrimSpace(after)
	if ok && after != "" {
		return after
	}
	return "商品含禁用品牌词，已拦截"
}

func successLimitFailMessage(err error) string {
	msg := err.Error()
	_, after, ok := strings.Cut(msg, ": ")
	after = strings.TrimSpace(after)
	if ok && after != "" {
		return "已达到" + after
	}
	return "已达到通道成功设置限制"
}

// firstNonEmptyHeader 获取第一个非空头信息。
func firstNonEmptyHeader(c *gin.Context, keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(c.GetHeader(key)); v != "" {
			return v
		}
	}
	return ""
}

// parseSiteBOrderJSON 解析 SiteB 订单 JSON。
func parseSiteBOrderJSON(payload []byte) string {
	trimmed := strings.TrimSpace(string(payload))
	if trimmed == "" {
		return ""
	}
	var wrapper struct {
		Order json.RawMessage `json:"order"`
	}
	if err := json.Unmarshal(payload, &wrapper); err == nil && len(wrapper.Order) > 0 {
		if len(wrapper.Order) > 0 && wrapper.Order[0] == '"' {
			var asString string
			if err := json.Unmarshal(wrapper.Order, &asString); err == nil {
				return strings.TrimSpace(asString)
			}
		}
		return strings.TrimSpace(string(wrapper.Order))
	}
	return trimmed
}
