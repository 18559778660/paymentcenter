package service

import (
	"net/url"
	"strings"
)

// GatewayAccess A 站网关探活。当前仅返回通道标识与就绪状态。
func (a *App) GatewayAccess(channel string) map[string]interface{} {
	channel = strings.TrimSpace(channel)
	return map[string]interface{}{
		"channel": channel,
		"status":  "ready",
	}
}

func (a *App) buildGatewayPayURL(query string) string {
	if a.gatewayBaseURL == "" || strings.TrimSpace(query) == "" {
		return ""
	}
	return a.gatewayBaseURL + "/api/gateway/pay?" + query
}

// channelPayQueryIdent 网关 ?channel= 取值：填了支付 CODE 用 CODE，否则用通道名。
func channelPayQueryIdent(name, payCode string) string {
	if code := strings.TrimSpace(payCode); code != "" {
		return code
	}
	return strings.TrimSpace(name)
}

// BuildGatewayURL 生成 A 站发起支付地址（POST）。
func (a *App) BuildGatewayURL(channelIdent string) string {
	channelIdent = strings.TrimSpace(channelIdent)
	if channelIdent == "" {
		return ""
	}
	return a.buildGatewayPayURL("channel=" + url.QueryEscape(channelIdent))
}

// BuildGroupGatewayURL 生成分组发起支付地址（POST）。
func (a *App) BuildGroupGatewayURL(groupCode string) string {
	groupCode = strings.TrimSpace(groupCode)
	if groupCode == "" {
		return ""
	}
	return a.buildGatewayPayURL("group=" + url.QueryEscape(groupCode))
}
