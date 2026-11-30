package service

import (
	"math/rand"
	"strings"

	"paymentcenter/internal/model"
	"paymentcenter/internal/store"
)

// gatewayRoute 网关选中的通道、账号，以及按分组进线时的分组。
// 金额限制按 分组 → 通道 → 账号 嵌套叠加，目前只启用通道一层。
type gatewayRoute struct {
	Channel *model.Channel
	Account *model.ChannelAccount
	Group   *model.ChannelGroup
}

// resolveGatewayRoute 解析网关路由。
func (a *App) resolveGatewayRoute(q GatewayPayQuery) (*gatewayRoute, error) {
	channelName := strings.TrimSpace(q.Channel)
	groupCode := strings.TrimSpace(q.Group)
	if channelName == "" && groupCode == "" {
		return nil, ErrGatewayRouteInvalid
	}
	if channelName != "" && groupCode != "" {
		return nil, ErrGatewayRouteInvalid
	}
	if channelName != "" {
		channel, err := a.store.FindChannelByName(channelName)
		if err != nil {
			if isNotFound(err) {
				return nil, ErrGatewayRouteInvalid
			}
			return nil, err
		}
		account, err := a.pickChannelAccount(channel.ID, nil)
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
	account, err := a.pickChannelAccount(0, accountIDs)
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
	return &gatewayRoute{Channel: channel, Account: account, Group: group}, nil
}

// pickChannelAccount 选择通道账号。
func (a *App) pickChannelAccount(channelID uint, accountIDs []uint) (*model.ChannelAccount, error) {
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
		if item.Status == model.ChannelAccountStatusEnabled {
			enabled = append(enabled, item)
		}
	}
	if len(enabled) == 0 {
		return nil, ErrGatewayAccountUnavailable
	}
	return &enabled[rand.Intn(len(enabled))], nil
}
