package service

import (
	"encoding/json"
	"fmt"
	"strings"

	"paymentcenter/internal/model"
)

// applyDisableBrandWords 通道禁用品牌词拦截：商品名或订单标题命中则拒绝建单。
func (a *App) applyDisableBrandWords(channel *model.Channel, subject, orderGoodsJSON string) error {
	if channel == nil {
		return nil
	}
	keywords := splitPipeKeywords(channel.DisableBrandWords)
	if len(keywords) == 0 {
		return nil
	}
	matched := matchReturnKeyword(collectBrandWordText(subject, orderGoodsJSON), keywords)
	if matched == "" {
		return nil
	}
	return fmt.Errorf("%w: 商品含禁用品牌词 %s", ErrGatewayBrandWordDenied, matched)
}

func collectBrandWordText(subject, orderGoodsJSON string) string {
	parts := make([]string, 0, 4)
	if s := strings.TrimSpace(subject); s != "" {
		parts = append(parts, s)
	}
	raw := strings.TrimSpace(orderGoodsJSON)
	if raw == "" {
		return strings.Join(parts, "\n")
	}
	items := make([]orderGoodsSnapshot, 0)
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		parts = append(parts, raw)
		return strings.Join(parts, "\n")
	}
	for _, item := range items {
		if name := strings.TrimSpace(item.Name); name != "" {
			parts = append(parts, name)
		}
	}
	return strings.Join(parts, "\n")
}
