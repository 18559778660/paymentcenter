package service

import (
	"fmt"
	"strings"
	"time"

	"paymentcenter/internal/model"
	"paymentcenter/internal/store"
)

const failAutoCloseLookbackDays = 30

// successLimitRule 一层成功设置。通道/分组的频率成功失败只对老客户按邮箱计数；账号仍按号统计。
type successLimitRule struct {
	Source          string
	PayFrequency    int
	SuccessCount    int
	FailCount       int
	FailAutoClose   int
	MaxSuccessCount int
	OldCustomerDays int
	PerOldCustomer  bool
	ScopeChannel    string
	ScopeAccountID  uint
	ScopeAccountIDs []uint
	ScopeGroupID    uint
	UngroupedOnly   bool
	ChannelID       uint
}

func successLimitRuleFromChannel(ch *model.Channel) successLimitRule {
	if ch == nil {
		return successLimitRule{}
	}
	return successLimitRule{
		Source:          "通道",
		PayFrequency:    ch.PayFrequency,
		SuccessCount:    ch.SuccessCount,
		FailCount:       ch.FailCount,
		FailAutoClose:   ch.FailAutoClose,
		OldCustomerDays: ch.OldCustomerDays,
		PerOldCustomer:  true,
		ScopeChannel:    ch.Name,
		ChannelID:       ch.ID,
		UngroupedOnly:   true,
	}
}

func successLimitRuleFromAccount(account *model.ChannelAccount) successLimitRule {
	if account == nil {
		return successLimitRule{}
	}
	return successLimitRule{
		Source:          "通道账号",
		PayFrequency:    account.PayFrequency,
		SuccessCount:    account.SuccessCountLimit,
		MaxSuccessCount: account.MaxSuccessCount,
		ScopeAccountID:  account.ID,
	}
}

func successLimitRuleFromGroup(group *model.ChannelGroup) successLimitRule {
	if group == nil {
		return successLimitRule{}
	}
	return successLimitRule{
		Source:          "通道分组",
		PayFrequency:    group.PayFrequency,
		SuccessCount:    group.SuccessCount,
		FailCount:       group.FailCount,
		OldCustomerDays: group.OldCustomerDays,
		PerOldCustomer:  true,
		ScopeGroupID:    group.ID,
	}
}

func (r successLimitRule) enabled() bool {
	if r.Source == "" {
		return false
	}
	if r.MaxSuccessCount > 0 {
		return true
	}
	if r.FailAutoClose > 0 {
		return true
	}
	return r.PayFrequency > 0 && (r.SuccessCount > 0 || r.FailCount > 0)
}

const (
	enableGroupSuccessLimit   = true // ?group= 走分组成功/失败次数，不套通道
	enableAccountSuccessLimit = true
)

// collectSuccessLimitRules 与日限同一套进线：通道+账号 或 分组+账号。已启用通道和账号。
func collectSuccessLimitRules(route *gatewayRoute) []successLimitRule {
	if route == nil {
		return nil
	}
	rules := make([]successLimitRule, 0, 3)
	if enableGroupSuccessLimit && route.Group != nil {
		rules = append(rules, successLimitRuleFromGroup(route.Group))
	}
	if route.Group == nil && route.Channel != nil {
		rules = append(rules, successLimitRuleFromChannel(route.Channel))
	}
	if enableAccountSuccessLimit && route.Account != nil {
		rules = append(rules, successLimitRuleFromAccount(route.Account))
	}
	return rules
}

func (a *App) applySuccessLimits(rules []successLimitRule, merchantID uint, email string) error {
	email = normalizeCustomerEmail(email)
	for _, rule := range rules {
		if !rule.enabled() {
			continue
		}
		if err := a.applySuccessLimitRule(rule, merchantID, email); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) applySuccessLimitRule(rule successLimitRule, merchantID uint, email string) error {
	if rule.MaxSuccessCount > 0 {
		paid, err := a.store.CountOrdersInDailyWindow(store.DailyOrderWindowFilter{
			Channel:       rule.ScopeChannel,
			AccountID:     rule.ScopeAccountID,
			AccountIDs:    rule.ScopeAccountIDs,
			GroupID:       rule.ScopeGroupID,
			UngroupedOnly: rule.UngroupedOnly,
			Statuses:      []model.OrderStatus{model.OrderStatusPaid},
		})
		if err != nil {
			return err
		}
		if int(paid) >= rule.MaxSuccessCount {
			return fmt.Errorf("%w: %s最多收款笔数 %d", ErrGatewaySuccessLimitReached, rule.Source, rule.MaxSuccessCount)
		}
	}
	if rule.PayFrequency > 0 && (rule.SuccessCount > 0 || rule.FailCount > 0) {
		if rule.PerOldCustomer {
			if err := a.applyOldCustomerFrequencyLimits(rule, merchantID, email); err != nil {
				return err
			}
		} else {
			orders, err := a.listSuccessLimitOrders(rule, 0, "")
			if err != nil {
				return err
			}
			if err := a.checkFrequencyCounts(rule, orders, false); err != nil {
				return err
			}
		}
	}
	if rule.FailAutoClose > 0 {
		orders, err := a.listSuccessLimitOrders(rule, 0, "")
		if err != nil {
			return err
		}
		if distinctUserFailStreak(orders) >= rule.FailAutoClose {
			a.closeChannelBySuccessLimit(rule, nil)
			return fmt.Errorf("%w: %s不同用户连续失败达到 %d，通道已关闭", ErrGatewaySuccessLimitReached, rule.Source, rule.FailAutoClose)
		}
	}
	return nil
}

// applyOldCustomerFrequencyLimits 通道/分组的支付频率+成功/失败次数：只对老客户按邮箱计数。
// 新客、没填邮箱、未配置老客户天数，都不走这套，也不再按通道/分组所有人加总。
func (a *App) applyOldCustomerFrequencyLimits(rule successLimitRule, merchantID uint, email string) error {
	if rule.OldCustomerDays <= 0 || email == "" || merchantID == 0 {
		return nil
	}
	old, err := a.isOldCustomer(rule, merchantID, email)
	if err != nil {
		return err
	}
	if !old {
		return nil
	}
	orders, err := a.listSuccessLimitOrders(rule, merchantID, email)
	if err != nil {
		return err
	}
	return a.checkFrequencyCounts(rule, orders, true)
}

func (a *App) isOldCustomer(rule successLimitRule, merchantID uint, email string) (bool, error) {
	since := time.Now().Add(-time.Duration(rule.OldCustomerDays) * 24 * time.Hour)
	n, err := a.store.CountOrdersInDailyWindow(store.DailyOrderWindowFilter{
		Since:         since,
		MerchantID:    merchantID,
		CustomerEmail: email,
		Channel:       rule.ScopeChannel,
		GroupID:       rule.ScopeGroupID,
		UngroupedOnly: rule.UngroupedOnly,
		Statuses:      []model.OrderStatus{model.OrderStatusPaid},
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (a *App) checkFrequencyCounts(rule successLimitRule, orders []model.Order, oldCustomer bool) error {
	label := rule.Source
	if oldCustomer {
		label += "老客户"
	}
	if rule.PayFrequency > 0 && rule.SuccessCount > 0 {
		paid := countOrdersByStatus(orders, model.OrderStatusPaid)
		if paid >= rule.SuccessCount {
			return fmt.Errorf("%w: %s%d天内成功次数 %d", ErrGatewaySuccessLimitReached, label, rule.PayFrequency, rule.SuccessCount)
		}
	}
	if rule.PayFrequency > 0 && rule.FailCount > 0 {
		if consecutiveFailCount(orders) >= rule.FailCount {
			return fmt.Errorf("%w: %s%d天内连续失败 %d 次", ErrGatewaySuccessLimitReached, label, rule.PayFrequency, rule.FailCount)
		}
	}
	return nil
}

func (a *App) handleChannelFailAutoClose(order *model.Order) {
	if order == nil || strings.TrimSpace(order.Channel) == "" {
		return
	}
	channel, err := a.store.FindChannelByName(strings.TrimSpace(order.Channel))
	if err != nil || channel == nil || channel.FailAutoClose <= 0 {
		return
	}
	if channel.Status == model.ChannelStatusDisabled {
		return
	}
	rule := successLimitRuleFromChannel(channel)
	orders, err := a.listSuccessLimitOrders(rule, 0, "")
	if err != nil {
		return
	}
	if distinctUserFailStreak(orders) >= rule.FailAutoClose {
		a.closeChannelBySuccessLimit(rule, order)
	}
}

func (a *App) closeChannelBySuccessLimit(rule successLimitRule, logOrder *model.Order) {
	if rule.ChannelID == 0 {
		return
	}
	if _, err := a.SetChannelStatus(rule.ChannelID, false, "system"); err != nil {
		return
	}
	a.appendOrderLogFromOrder(logOrder, model.OrderLogTypeFailLog,
		fmt.Sprintf("%s不同用户连续失败达到 %d，已自动关闭通道", rule.Source, rule.FailAutoClose))
}

func (a *App) listSuccessLimitOrders(rule successLimitRule, merchantID uint, email string) ([]model.Order, error) {
	days := rule.PayFrequency
	if days <= 0 {
		days = failAutoCloseLookbackDays
	}
	since := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	if rule.ScopeChannel == "" && rule.ScopeAccountID == 0 && len(rule.ScopeAccountIDs) == 0 && rule.ScopeGroupID == 0 {
		return nil, nil
	}
	return a.store.ListOrdersInDailyWindow(store.DailyOrderWindowFilter{
		Since:         since,
		MerchantID:    merchantID,
		CustomerEmail: email,
		Channel:       rule.ScopeChannel,
		AccountID:     rule.ScopeAccountID,
		AccountIDs:    rule.ScopeAccountIDs,
		GroupID:       rule.ScopeGroupID,
		UngroupedOnly: rule.UngroupedOnly,
		Statuses: []model.OrderStatus{
			model.OrderStatusPaid,
			model.OrderStatusFailed,
		},
	})
}

func normalizeCustomerEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func countOrdersByStatus(orders []model.Order, status model.OrderStatus) int {
	n := 0
	for _, order := range orders {
		if order.Status == status {
			n++
		}
	}
	return n
}

// consecutiveFailCount 按更新时间从近到远，直到遇到成功单，中间失败笔数。
func consecutiveFailCount(orders []model.Order) int {
	n := 0
	for _, order := range orders {
		switch order.Status {
		case model.OrderStatusPaid:
			return n
		case model.OrderStatusFailed:
			n++
		}
	}
	return n
}

// distinctUserFailStreak 连续失败里有多少个不同用户（邮箱优先，否则 IP）。
func distinctUserFailStreak(orders []model.Order) int {
	seen := map[string]struct{}{}
	for _, order := range orders {
		switch order.Status {
		case model.OrderStatusPaid:
			return len(seen)
		case model.OrderStatusFailed:
			seen[orderCustomerKey(order)] = struct{}{}
		}
	}
	return len(seen)
}

func orderCustomerKey(order model.Order) string {
	email := strings.ToLower(strings.TrimSpace(order.CustomerEmail))
	if email != "" {
		return "e:" + email
	}
	ip := strings.TrimSpace(order.CustomerIP)
	if ip != "" {
		return "ip:" + ip
	}
	return "id:" + strings.TrimSpace(order.ID)
}
