package service

import (
	"fmt"
	"strings"

	"paymentcenter/internal/model"
	"paymentcenter/internal/store"
)

// accessLimitRule 货币/国家/卡类型限制。空列表表示不限制。
// 优先国家不拦截，只给后续分组/账号分流打分用。
type accessLimitRule struct {
	Source           string
	Currencies       []string
	AllowCountries   []string
	DisableCountries []string
	PreferCountries  []string
	AllowCardTypes   []string
	DisableCardTypes []string
}

func accessLimitRuleFromChannel(ch *model.Channel) accessLimitRule {
	if ch == nil {
		return accessLimitRule{}
	}
	return accessLimitRule{
		Source:           "通道",
		Currencies:       []string(ch.Currencies),
		AllowCountries:   []string(ch.AllowCountries),
		DisableCountries: []string(ch.DisableCountries),
		PreferCountries:  []string(ch.PreferCountries),
		AllowCardTypes:   []string(ch.AllowCardTypes),
		DisableCardTypes: []string(ch.DisableCardTypes),
	}
}

func accessLimitRuleFromAccount(account *model.ChannelAccount) accessLimitRule {
	if account == nil {
		return accessLimitRule{}
	}
	return accessLimitRule{
		Source:           "通道账号",
		Currencies:       []string(account.Currencies),
		AllowCountries:   []string(account.AllowCountries),
		DisableCountries: []string(account.DisableCountries),
		PreferCountries:  []string(account.PreferCountries),
		AllowCardTypes:   []string(account.AllowCardTypes),
		DisableCardTypes: []string(account.DisableCardTypes),
	}
}

func accessLimitRuleFromGroup(group *model.ChannelGroup) accessLimitRule {
	if group == nil {
		return accessLimitRule{}
	}
	return accessLimitRule{
		Source:           "通道分组",
		AllowCountries:   []string(group.AllowCountries),
		DisableCountries: []string(group.DisableCountries),
		PreferCountries:  []string(group.PreferCountries),
		AllowCardTypes:   []string(group.AllowCardTypes),
		DisableCardTypes: []string(group.DisableCardTypes),
	}
}

func (r accessLimitRule) enabled() bool {
	return r.Source != "" && (len(r.Currencies) > 0 ||
		len(r.AllowCountries) > 0 ||
		len(r.DisableCountries) > 0 ||
		len(r.AllowCardTypes) > 0 ||
		len(r.DisableCardTypes) > 0)
}

const (
	enableGroupAccessLimit   = true // ?group= 走分组国家/卡类型限制，不套通道
	enableAccountAccessLimit = true
)

func collectAccessLimitRules(route *gatewayRoute) []accessLimitRule {
	if route == nil {
		return nil
	}
	rules := make([]accessLimitRule, 0, 3)
	if enableGroupAccessLimit && route.Group != nil {
		rules = append(rules, accessLimitRuleFromGroup(route.Group))
	}
	if route.Group == nil && route.Channel != nil {
		rules = append(rules, accessLimitRuleFromChannel(route.Channel))
	}
	if enableAccountAccessLimit && route.Account != nil {
		rules = append(rules, accessLimitRuleFromAccount(route.Account))
	}
	return rules
}

func (a *App) applyAccessLimits(currency, country, cardType string, rules []accessLimitRule) error {
	countryCode := a.normalizeCountryCode(country)
	currencyCode := strings.ToUpper(strings.TrimSpace(currency))
	cardCode := strings.ToLower(strings.TrimSpace(cardType))
	for _, rule := range rules {
		if !rule.enabled() {
			continue
		}
		if err := applyAccessLimitRule(rule, currencyCode, countryCode, cardCode); err != nil {
			return err
		}
	}
	return nil
}

func applyAccessLimitRule(rule accessLimitRule, currency, country, cardType string) error {
	if len(rule.Currencies) > 0 {
		if currency == "" || !containsFold(rule.Currencies, currency) {
			return fmt.Errorf("%w: %s不支持货币 %s", ErrGatewayAccessDenied, rule.Source, currency)
		}
	}
	if len(rule.AllowCountries) > 0 {
		if country == "" || !containsFold(rule.AllowCountries, country) {
			return fmt.Errorf("%w: %s仅支持指定国家", ErrGatewayAccessDenied, rule.Source)
		}
	}
	if len(rule.DisableCountries) > 0 && country != "" && containsFold(rule.DisableCountries, country) {
		return fmt.Errorf("%w: %s已禁用该国家", ErrGatewayAccessDenied, rule.Source)
	}
	// 建单时 A 站还没有卡号，卡类型先空过；有卡类型时再拦。
	if cardType != "" && len(rule.AllowCardTypes) > 0 && !containsFold(rule.AllowCardTypes, cardType) {
		return fmt.Errorf("%w: %s不支持该卡类型", ErrGatewayAccessDenied, rule.Source)
	}
	if cardType != "" && len(rule.DisableCardTypes) > 0 && containsFold(rule.DisableCardTypes, cardType) {
		return fmt.Errorf("%w: %s已禁用该卡类型", ErrGatewayAccessDenied, rule.Source)
	}
	return nil
}

func containsFold(list []string, value string) bool {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" {
		return false
	}
	for _, item := range list {
		if strings.ToUpper(strings.TrimSpace(item)) == value {
			return true
		}
	}
	return false
}

func (a *App) normalizeCountryCode(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	upper := strings.ToUpper(raw)
	if item, err := a.store.FindCountryByCode(upper); err == nil && item != nil {
		return strings.ToUpper(strings.TrimSpace(item.Code))
	}
	list, err := a.store.ListCountries(store.CountryListFilter{})
	if err != nil {
		return upper
	}
	for _, item := range list {
		if strings.EqualFold(item.Code, raw) || strings.EqualFold(item.Name, raw) {
			return strings.ToUpper(strings.TrimSpace(item.Code))
		}
	}
	return upper
}
