package service

import (
	"fmt"
	"time"

	"paymentcenter/internal/model"
	"paymentcenter/internal/store"
)

// beijingLocation 日限窗口按北京时间切天；账号后续用 ResetHour。
var beijingLocation = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}()

// dailyLimitRule 一层日限。通道 / 账号 / 分组字段相同，金额按 USD。
type dailyLimitRule struct {
	Source          string
	OrderLimit      int
	AmountLimitUSD  float64
	ResetHour       int
	ScopeChannel    string
	ScopeAccountID  uint
	ScopeAccountIDs []uint
	ScopeGroupID    uint
	UngroupedOnly   bool
}

func dailyLimitRuleFromChannel(ch *model.Channel) dailyLimitRule {
	if ch == nil {
		return dailyLimitRule{}
	}
	return dailyLimitRule{
		Source:         "通道",
		OrderLimit:     ch.DailyOrderLimit,
		AmountLimitUSD: ch.DailyAmountLimit,
		ResetHour:      0,
		ScopeChannel:   ch.Name,
		UngroupedOnly:  true,
	}
}

func dailyLimitRuleFromAccount(account *model.ChannelAccount) dailyLimitRule {
	if account == nil {
		return dailyLimitRule{}
	}
	return dailyLimitRule{
		Source:         "通道账号",
		OrderLimit:     account.DailyOrderLimit,
		AmountLimitUSD: account.DailyAmountLimit,
		ResetHour:      account.ResetHour,
		ScopeAccountID: account.ID,
	}
}

func dailyLimitRuleFromGroup(group *model.ChannelGroup) dailyLimitRule {
	if group == nil {
		return dailyLimitRule{}
	}
	return dailyLimitRule{
		Source:         "通道分组",
		OrderLimit:     group.DailyOrderLimit,
		AmountLimitUSD: group.DailyAmountLimit,
		ResetHour:      0,
		ScopeGroupID:   group.ID,
	}
}

func (r dailyLimitRule) enabled() bool {
	return r.Source != "" && (r.OrderLimit > 0 || r.AmountLimitUSD > 0)
}

const (
	enableGroupDailyLimit   = true // ?group= 走分组日限（只算走该分组网关的单），不套通道
	enableAccountDailyLimit = true // 抽中账号后叠加账号日限，按账号重置时间切天
)

// collectDailyLimitRules 与金额限制同一套进线：通道+账号 或 分组+账号。
// 已启用通道和账号；?group= 先不套通道日限。
func collectDailyLimitRules(route *gatewayRoute) []dailyLimitRule {
	if route == nil {
		return nil
	}
	rules := make([]dailyLimitRule, 0, 3)
	if enableGroupDailyLimit && route.Group != nil {
		rules = append(rules, dailyLimitRuleFromGroup(route.Group))
	}
	if route.Group == nil && route.Channel != nil {
		rules = append(rules, dailyLimitRuleFromChannel(route.Channel))
	}
	if enableAccountDailyLimit && route.Account != nil {
		rules = append(rules, dailyLimitRuleFromAccount(route.Account))
	}
	return rules
}

// applyDailyLimits 按日限单数、日限金额拦截。0 表示这层不限制。
func (a *App) applyDailyLimits(amountMinor int64, payCurrency string, rules []dailyLimitRule) error {
	for _, rule := range rules {
		if !rule.enabled() {
			continue
		}
		if err := a.applyDailyLimitRule(amountMinor, payCurrency, rule); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) applyDailyLimitRule(amountMinor int64, payCurrency string, rule dailyLimitRule) error {
	recv, err := a.dailyWindowUsage(rule, []model.OrderStatus{
		model.OrderStatusPaid,
		model.OrderStatusPending,
	})
	if err != nil {
		return err
	}
	if rule.OrderLimit > 0 && recv.Count >= rule.OrderLimit {
		return fmt.Errorf("%w: %s日限单数 %d", ErrGatewayDailyLimitReached, rule.Source, rule.OrderLimit)
	}
	orderUSD := roundMoney2(a.convertMajorAmount(stripeMinorToMajor(amountMinor, payCurrency), payCurrency, "USD"))
	if rule.AmountLimitUSD > 0 && recv.AmountUSD+orderUSD > rule.AmountLimitUSD+amountLimitMoneyEpsilon {
		return fmt.Errorf("%w: %s日限金额 %.2f USD", ErrGatewayDailyLimitReached, rule.Source, rule.AmountLimitUSD)
	}
	return nil
}

type dailyRecvStat struct {
	Count     int
	AmountUSD float64
}

func (a *App) dailyWindowUsage(rule dailyLimitRule, statuses []model.OrderStatus) (dailyRecvStat, error) {
	if rule.ScopeChannel == "" && rule.ScopeAccountID == 0 && len(rule.ScopeAccountIDs) == 0 && rule.ScopeGroupID == 0 {
		return dailyRecvStat{}, nil
	}
	since := dailyWindowStart(time.Now(), rule.ResetHour)
	orders, err := a.store.ListOrdersInDailyWindow(store.DailyOrderWindowFilter{
		Since:         since,
		Channel:       rule.ScopeChannel,
		AccountID:     rule.ScopeAccountID,
		AccountIDs:    rule.ScopeAccountIDs,
		GroupID:       rule.ScopeGroupID,
		UngroupedOnly: rule.UngroupedOnly,
		Statuses:      statuses,
	})
	if err != nil {
		return dailyRecvStat{}, err
	}
	return a.sumDailyRecv(orders), nil
}

func (a *App) sumDailyRecv(orders []model.Order) dailyRecvStat {
	var stat dailyRecvStat
	for _, order := range orders {
		stat.Count++
		stat.AmountUSD += a.convertMajorAmount(stripeMinorToMajor(order.Amount, order.Currency), order.Currency, "USD")
	}
	stat.AmountUSD = roundMoney2(stat.AmountUSD)
	return stat
}

func (a *App) fillChannelDailyRecv(row *ChannelListItem) {
	if row == nil {
		return
	}
	stat, err := a.dailyWindowUsage(dailyLimitRule{
		Source:        "通道",
		ScopeChannel:  row.Name,
		ResetHour:     0,
		UngroupedOnly: true,
	}, []model.OrderStatus{model.OrderStatusPaid})
	if err != nil {
		return
	}
	row.DailyRecvCount = stat.Count
	row.DailyRecvAmount = stat.AmountUSD
}

func (a *App) fillGroupDailyRecv(row *ChannelGroupListItem) {
	if row == nil || row.ID == 0 {
		return
	}
	stat, err := a.dailyWindowUsage(dailyLimitRule{
		Source:       "通道分组",
		ScopeGroupID: row.ID,
		ResetHour:    0,
	}, []model.OrderStatus{model.OrderStatusPaid})
	if err != nil {
		return
	}
	row.DailyRecvCount = stat.Count
	row.DailyRecvAmount = stat.AmountUSD
}

func (a *App) fillAccountDailyRecv(row *ChannelAccountListItem) {
	if row == nil || row.ID == 0 {
		return
	}
	stat, err := a.dailyWindowUsage(dailyLimitRule{
		Source:         "通道账号",
		ScopeAccountID: row.ID,
		ResetHour:      row.ResetHour,
	}, []model.OrderStatus{model.OrderStatusPaid})
	if err != nil {
		return
	}
	row.DailyRecvCount = stat.Count
	row.DailyRecvAmount = stat.AmountUSD
}

type remainAccount struct {
	id         uint
	resetHour  int
	dailyLimit float64
	bucketIDs  []uint
}

type remainStat struct {
	Total   float64
	Balance float64
}

// computeRemainByBucket 总额=启用账号日限之和，余额=总额-这些账号当日已支付日收（按各自 ResetHour）。
func (a *App) computeRemainByBucket(accounts []remainAccount) map[uint]remainStat {
	out := make(map[uint]remainStat)
	if len(accounts) == 0 {
		return out
	}
	now := time.Now()
	accountIDs := make([]uint, 0, len(accounts))
	sinceByAccount := make(map[uint]time.Time, len(accounts))
	bucketsByAccount := make(map[uint][]uint, len(accounts))
	var minSince time.Time
	for _, account := range accounts {
		for _, bucketID := range account.bucketIDs {
			st := out[bucketID]
			st.Total += account.dailyLimit
			out[bucketID] = st
		}
		accountIDs = append(accountIDs, account.id)
		since := dailyWindowStart(now, account.resetHour)
		sinceByAccount[account.id] = since
		bucketsByAccount[account.id] = account.bucketIDs
		if minSince.IsZero() || since.Before(minSince) {
			minSince = since
		}
	}
	for id, st := range out {
		st.Total = roundMoney2(st.Total)
		st.Balance = st.Total
		out[id] = st
	}

	orders, err := a.store.ListOrdersInDailyWindow(store.DailyOrderWindowFilter{
		Since:      minSince,
		AccountIDs: accountIDs,
		Statuses:   []model.OrderStatus{model.OrderStatusPaid},
		SkipLimit:  true,
	})
	if err != nil {
		return out
	}
	recvByBucket := make(map[uint]float64, len(out))
	for _, order := range orders {
		since, ok := sinceByAccount[order.ChannelAccountID]
		if !ok || order.UpdatedAt.Before(since) {
			continue
		}
		usd := a.convertMajorAmount(
			stripeMinorToMajor(order.Amount, order.Currency),
			order.Currency,
			"USD",
		)
		for _, bucketID := range bucketsByAccount[order.ChannelAccountID] {
			recvByBucket[bucketID] += usd
		}
	}
	for id, st := range out {
		st.Balance = roundMoney2(st.Total - roundMoney2(recvByBucket[id]))
		out[id] = st
	}
	return out
}

func remainAccountFromEnabled(account model.ChannelAccount, bucketIDs []uint) (remainAccount, bool) {
	if account.Status != model.ChannelAccountStatusEnabled || len(bucketIDs) == 0 {
		return remainAccount{}, false
	}
	return remainAccount{
		id:         account.ID,
		resetHour:  account.ResetHour,
		dailyLimit: account.DailyAmountLimit,
		bucketIDs:  bucketIDs,
	}, true
}

// applyChannelRemain 通道列表剩余金额：该通道下启用账号。
func (a *App) applyChannelRemain(rows []ChannelListItem) []ChannelListItem {
	if len(rows) == 0 {
		return rows
	}
	needed := make(map[uint]struct{}, len(rows))
	for i := range rows {
		needed[rows[i].ID] = struct{}{}
		rows[i].TotalAmount = 0
		rows[i].Balance = 0
	}
	accounts, err := a.store.ListChannelAccounts(store.ChannelAccountListFilter{})
	if err != nil {
		return rows
	}
	items := make([]remainAccount, 0)
	for _, account := range accounts {
		if _, ok := needed[account.ChannelID]; !ok {
			continue
		}
		item, ok := remainAccountFromEnabled(account, []uint{account.ChannelID})
		if !ok {
			continue
		}
		items = append(items, item)
	}
	stats := a.computeRemainByBucket(items)
	for i := range rows {
		st := stats[rows[i].ID]
		rows[i].TotalAmount = st.Total
		rows[i].Balance = st.Balance
	}
	return rows
}

// applyGroupRemain 分组列表剩余金额：该分组内启用账号，算法与通道列表相同。
func (a *App) applyGroupRemain(rows []ChannelGroupListItem) []ChannelGroupListItem {
	if len(rows) == 0 {
		return rows
	}
	needed := make(map[uint]struct{}, len(rows))
	groupIDs := make([]uint, 0, len(rows))
	for i := range rows {
		needed[rows[i].ID] = struct{}{}
		groupIDs = append(groupIDs, rows[i].ID)
		rows[i].TotalAmount = 0
		rows[i].Balance = 0
	}
	members, err := a.store.ListChannelGroupMembersByGroupIDs(groupIDs)
	if err != nil {
		return rows
	}
	accounts, err := a.store.ListChannelAccounts(store.ChannelAccountListFilter{})
	if err != nil {
		return rows
	}
	bucketsByAccount := make(map[uint][]uint, len(members))
	for _, member := range members {
		if _, ok := needed[member.GroupID]; !ok {
			continue
		}
		bucketsByAccount[member.ChannelAccountID] = append(bucketsByAccount[member.ChannelAccountID], member.GroupID)
	}
	items := make([]remainAccount, 0)
	for _, account := range accounts {
		item, ok := remainAccountFromEnabled(account, bucketsByAccount[account.ID])
		if !ok {
			continue
		}
		items = append(items, item)
	}
	stats := a.computeRemainByBucket(items)
	for i := range rows {
		st := stats[rows[i].ID]
		rows[i].TotalAmount = st.Total
		rows[i].Balance = st.Balance
	}
	return rows
}

// dailyWindowStart 北京时间当日 ResetHour 点；已过该点用今天，否则用昨天。
func dailyWindowStart(now time.Time, resetHour int) time.Time {
	if resetHour < 0 {
		resetHour = 0
	}
	if resetHour > 23 {
		resetHour = 23
	}
	nowBJ := now.In(beijingLocation)
	start := time.Date(nowBJ.Year(), nowBJ.Month(), nowBJ.Day(), resetHour, 0, 0, 0, beijingLocation)
	if nowBJ.Before(start) {
		start = start.Add(-24 * time.Hour)
	}
	return start
}
