package service

import (
	"math/rand"
	"strings"

	"paymentcenter/internal/model"
	"paymentcenter/internal/store"
)

// gatewayRoute 网关选中的通道、账号，以及按分组进线时的分组。
// 金额限制按 分组 → 通道 → 账号 嵌套叠加；?group= 跳过通道，走分组+账号。
type gatewayRoute struct {
	Channel         *model.Channel
	Account         *model.ChannelAccount
	Group           *model.ChannelGroup
	GroupAccountIDs []uint
}

// resolveGatewayRoute 解析网关路由。country 用于账号优先国家分流。
func (a *App) resolveGatewayRoute(q GatewayPayQuery, country string) (*gatewayRoute, error) {
	channelName := strings.TrimSpace(q.Channel)
	groupCode := strings.TrimSpace(q.Group)
	if channelName == "" && groupCode == "" {
		return nil, ErrGatewayRouteInvalid
	}
	if channelName != "" && groupCode != "" {
		return nil, ErrGatewayRouteInvalid
	}
	if channelName != "" {
		channel, err := a.findChannelForPayQuery(channelName)
		if err != nil {
			if isNotFound(err) {
				return nil, ErrGatewayRouteInvalid
			}
			return nil, err
		}
		account, err := a.pickChannelAccount(channel.ID, nil, country, nil)
		if err != nil {
			return nil, err
		}
		return &gatewayRoute{Channel: channel, Account: account}, nil
	}
	group, err := a.store.FindChannelGroupByCode(groupCode)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrGatewayRouteInvalid
		}
		return nil, err
	}
	accountIDs, err := a.store.ListChannelGroupMemberAccountIDs(group.ID)
	if err != nil {
		return nil, err
	}
	account, err := a.pickChannelAccount(0, accountIDs, country, []string(group.PreferCountries))
	if err != nil {
		return nil, err
	}
	channel, err := a.store.GetChannelByID(account.ChannelID)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrGatewayRouteInvalid
		}
		return nil, err
	}
	return &gatewayRoute{Channel: channel, Account: account, Group: group, GroupAccountIDs: accountIDs}, nil
}

// pickChannelAccount 选择通道账号。优先国家：账号命中 > 分组命中（组内全员）> 全部启用，再按排序抽。
func (a *App) pickChannelAccount(channelID uint, accountIDs []uint, country string, groupPrefer []string) (*model.ChannelAccount, error) {
	var accounts []model.ChannelAccount
	var err error
	if channelID > 0 {
		cid := channelID
		accounts, err = a.store.ListChannelAccounts(store.ChannelAccountListFilter{
			ChannelID: &cid,
		})
	} else {
		all, listErr := a.store.ListChannelAccounts(store.ChannelAccountListFilter{})
		if listErr != nil {
			return nil, listErr
		}
		idSet := make(map[uint]struct{}, len(accountIDs))
		for _, id := range accountIDs {
			idSet[id] = struct{}{}
		}
		for _, item := range all {
			if _, ok := idSet[item.ID]; ok {
				accounts = append(accounts, item)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	enabled := make([]model.ChannelAccount, 0, len(accounts))
	for _, item := range accounts {
		if item.Status != model.ChannelAccountStatusEnabled || channelAccountClosedForRouting(item) {
			continue
		}
		if a.closeChannelAccountIfUnpaidTimeout(item.ID) {
			continue
		}
		enabled = append(enabled, item)
	}
	if len(enabled) == 0 {
		return nil, ErrGatewayAccountUnavailable
	}
	pool := enabled
	countryCode := a.normalizeCountryCode(country)
	if countryCode != "" {
		preferred := preferredAccountsByCountry(enabled, countryCode)
		if len(preferred) == 0 && containsFold(groupPrefer, countryCode) {
			preferred = enabled
		}
		if len(preferred) > 0 {
			pool = preferred
		}
	}
	return pickAccountBySort(pool), nil
}

// findChannelForPayQuery 解析 ?channel=。填了支付 CODE 的通道只认 CODE，通道名入口作废。
func (a *App) findChannelForPayQuery(param string) (*model.Channel, error) {
	param = strings.TrimSpace(param)
	if param == "" {
		return nil, ErrGatewayRouteInvalid
	}
	byCode, err := a.store.FindChannelByPayCode(param)
	if err == nil {
		return byCode, nil
	}
	if !isNotFound(err) {
		return nil, err
	}
	byName, err := a.store.FindChannelByName(param)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(byName.PayCode) != "" {
		return nil, ErrGatewayRouteInvalid
	}
	return byName, nil
}

func pickAccountBySort(pool []model.ChannelAccount) *model.ChannelAccount {
	best := pool[0].Sort
	for i := 1; i < len(pool); i++ {
		if pool[i].Sort < best {
			best = pool[i].Sort
		}
	}
	tied := make([]model.ChannelAccount, 0, len(pool))
	for _, item := range pool {
		if item.Sort == best {
			tied = append(tied, item)
		}
	}
	return &tied[rand.Intn(len(tied))]
}

func preferredAccountsByCountry(accounts []model.ChannelAccount, country string) []model.ChannelAccount {
	out := make([]model.ChannelAccount, 0)
	for _, item := range accounts {
		if containsFold([]string(item.PreferCountries), country) {
			out = append(out, item)
		}
	}
	return out
}
