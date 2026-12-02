package service

import (
	"fmt"
	"strings"

	"paymentcenter/internal/model"
)

// handleReturnKeywordsCloseAccount 通道返回关键词命中时，关闭这笔订单用的通道账号。
// 邮件暂不发送。
func (a *App) handleReturnKeywordsCloseAccount(order *model.Order, text string) {
	if order == nil || order.ChannelAccountID == 0 {
		return
	}
	haystack := strings.TrimSpace(text)
	if haystack == "" {
		haystack = strings.TrimSpace(order.ErrorMessage)
	}
	if haystack == "" {
		return
	}

	channelName := strings.TrimSpace(order.Channel)
	if channelName == "" {
		return
	}
	channel, err := a.store.FindChannelByName(channelName)
	if err != nil || channel == nil {
		return
	}
	keywords := parseReturnKeywords(channel.ReturnKeywords)
	if len(keywords) == 0 {
		return
	}
	matched := matchReturnKeyword(haystack, keywords)
	if matched == "" {
		return
	}

	account, err := a.store.GetChannelAccountByID(order.ChannelAccountID)
	if err != nil || account == nil {
		return
	}
	if account.Status == model.ChannelAccountStatusDisabled {
		return
	}
	if _, err := a.SetChannelAccountStatus(account.ID, false, "system"); err != nil {
		a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog,
			fmt.Sprintf("命中返回关键词「%s」，关闭通道账号失败: %s", matched, err.Error()))
		return
	}
	a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog,
		fmt.Sprintf("命中返回关键词「%s」，已自动关闭通道账号 %d", matched, account.ID))
}

func parseReturnKeywords(raw string) []string {
	return splitPipeKeywords(raw)
}

func splitPipeKeywords(raw string) []string {
	parts := strings.Split(raw, "||")
	out := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key := strings.ToLower(part)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, part)
	}
	return out
}

func matchReturnKeyword(text string, keywords []string) string {
	hay := strings.ToLower(text)
	for _, keyword := range keywords {
		if keyword != "" && strings.Contains(hay, strings.ToLower(keyword)) {
			return keyword
		}
	}
	return ""
}
