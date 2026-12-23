package service

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"paymentcenter/internal/model"
	"paymentcenter/internal/store"
)

const logisticsTimeLayout = "2006-01-02 15:04:05"

// LogisticsOrderItem 物流列表行。
type LogisticsOrderItem struct {
	ID             uint   `json:"id"`
	MerchantID     uint   `json:"merchantId"`
	Merchant       string `json:"merchant"`
	SerialNo       string `json:"serialNo"`
	OrderNo        string `json:"orderNo"`
	AccountID      uint   `json:"accountId"`
	Account        string `json:"account"`
	Channel        string `json:"channel"`
	TrackingNo     string `json:"trackingNo"`
	Status         string `json:"status"`
	Email          string `json:"email"`
	Carrier        string `json:"carrier"`
	CarrierCode    string `json:"carrierCode"`
	PaymentOrderID string `json:"paymentOrderId"`
	ImportedAt     string `json:"importedAt"`
	PaidAt         string `json:"paidAt"`
}

type LogisticsOrderListQuery struct {
	MerchantID  uint
	OrderNo     string
	TrackingNo  string
	Email       string
	AccountID   uint
	Status      string
	CreatedFrom string
	CreatedTo   string
	PaidFrom    string
	PaidTo      string
}

type LogisticsImportResult struct {
	Imported int `json:"imported"`
	Matched  int `json:"matched"`
}

func (a *App) ListLogisticsOrders(q LogisticsOrderListQuery) ([]LogisticsOrderItem, error) {
	list, err := a.store.ListLogisticsOrders(store.LogisticsOrderListFilter{
		MerchantID:       q.MerchantID,
		OrderNo:          strings.TrimSpace(q.OrderNo),
		TrackingNo:       strings.TrimSpace(q.TrackingNo),
		Email:            strings.TrimSpace(q.Email),
		ChannelAccountID: q.AccountID,
		Status:           strings.TrimSpace(q.Status),
		CreatedFrom:      q.CreatedFrom,
		CreatedTo:        q.CreatedTo,
		PaidFrom:         q.PaidFrom,
		PaidTo:           q.PaidTo,
	})
	if err != nil {
		return nil, err
	}
	merchantIDs := make([]uint, 0)
	accountIDs := make([]uint, 0)
	seenMerchant := map[uint]bool{}
	seenAccount := map[uint]bool{}
	for _, item := range list {
		if item.MerchantID > 0 && !seenMerchant[item.MerchantID] {
			seenMerchant[item.MerchantID] = true
			merchantIDs = append(merchantIDs, item.MerchantID)
		}
		if item.ChannelAccountID > 0 && !seenAccount[item.ChannelAccountID] {
			seenAccount[item.ChannelAccountID] = true
			accountIDs = append(accountIDs, item.ChannelAccountID)
		}
	}
	merchants, err := a.store.GetMerchantsByIDs(merchantIDs)
	if err != nil {
		return nil, err
	}
	merchantNames := map[uint]string{}
	for _, m := range merchants {
		merchantNames[m.ID] = logisticsMerchantLabel(m)
	}
	accounts, err := a.store.GetChannelAccountsByIDs(accountIDs)
	if err != nil {
		return nil, err
	}
	accountMap := map[uint]model.ChannelAccount{}
	for _, acc := range accounts {
		accountMap[acc.ID] = acc
	}
	siteBDomains, err := a.loadAccountSiteBDomains(accountMap)
	if err != nil {
		return nil, err
	}
	channelNames := map[uint]string{}
	accountNames := map[uint]string{}
	accountChannels := map[uint]string{}
	for _, acc := range accounts {
		accountNames[acc.ID] = channelAccountDisplay(acc, siteBDomains[acc.SiteBID])
		name, ok := channelNames[acc.ChannelID]
		if !ok {
			if ch, err := a.store.GetChannelByID(acc.ChannelID); err == nil && ch != nil {
				name = strings.TrimSpace(ch.Name)
			}
			channelNames[acc.ChannelID] = name
		}
		accountChannels[acc.ID] = name
	}

	out := make([]LogisticsOrderItem, 0, len(list))
	for _, item := range list {
		row := LogisticsOrderItem{
			ID:             item.ID,
			MerchantID:     item.MerchantID,
			Merchant:       merchantNames[item.MerchantID],
			SerialNo:       item.SerialNo,
			OrderNo:        item.OrderNo,
			AccountID:      item.ChannelAccountID,
			Account:        accountNames[item.ChannelAccountID],
			Channel:        accountChannels[item.ChannelAccountID],
			TrackingNo:     item.TrackingNo,
			Status:         item.Status,
			Email:          item.Email,
			Carrier:        item.Carrier,
			CarrierCode:    item.CarrierCode,
			PaymentOrderID: item.PaymentOrderID,
			ImportedAt:     item.CreatedAt.Format(logisticsTimeLayout),
		}
		if row.Carrier == "" {
			row.Carrier = item.CarrierCode
		}
		if item.PaidAt != nil {
			row.PaidAt = item.PaidAt.Format(logisticsTimeLayout)
		}
		out = append(out, row)
	}
	return out, nil
}

func logisticsMerchantLabel(m model.Merchant) string {
	if v := strings.TrimSpace(m.Account); v != "" {
		return v
	}
	return strings.TrimSpace(m.Name)
}

// channelAccountDisplay 拼成「启用/禁用-账号名[-别名]-B站域名」。
func channelAccountDisplay(acc model.ChannelAccount, siteB string) string {
	status := "禁用"
	if acc.Status == model.ChannelAccountStatusEnabled {
		status = "启用"
	}
	parts := []string{status}
	accountNo := strings.TrimSpace(acc.AccountNo)
	alias := strings.TrimSpace(acc.Alias)
	if accountNo != "" {
		parts = append(parts, accountNo)
	}
	if alias != "" && alias != accountNo {
		parts = append(parts, alias)
	}
	if site := strings.TrimSpace(siteB); site != "" {
		parts = append(parts, site)
	}
	return strings.Join(parts, "-")
}

func (a *App) loadAccountSiteBDomains(accountMap map[uint]model.ChannelAccount) (map[uint]string, error) {
	ids := make([]uint, 0)
	seen := map[uint]bool{}
	for _, acc := range accountMap {
		if acc.SiteBID > 0 && !seen[acc.SiteBID] {
			seen[acc.SiteBID] = true
			ids = append(ids, acc.SiteBID)
		}
	}
	out := map[uint]string{}
	if len(ids) == 0 {
		return out, nil
	}
	sites, err := a.store.GetSiteBsByIDs(ids)
	if err != nil {
		return nil, err
	}
	for _, site := range sites {
		out[site.ID] = strings.TrimSpace(site.Domain)
	}
	return out, nil
}

// ImportLogisticsOrders 按模板导入物流单，并用该商户的支付订单补齐邮箱和收款账号。
func (a *App) ImportLogisticsOrders(merchantID uint, filename string, data []byte, operator string) (*LogisticsImportResult, error) {
	if merchantID == 0 {
		return nil, errors.New("请选择商户")
	}
	merchant, err := a.store.GetMerchantByID(merchantID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, errors.New("商户不存在")
		}
		return nil, err
	}
	rows, err := parseLogisticsImportFile(filename, data)
	if err != nil {
		return nil, err
	}

	merchantOrders := map[string]struct{}{}
	orderIDs := map[string]struct{}{}
	providerRefs := map[string]struct{}{}
	sns := map[uint]struct{}{}
	for _, row := range rows {
		merchantOrders[row.OrderNo] = struct{}{}
		orderIDs[row.OrderNo] = struct{}{}
		if row.SerialNo != "" {
			orderIDs[row.SerialNo] = struct{}{}
			providerRefs[row.SerialNo] = struct{}{}
			if n, err := strconv.ParseUint(row.SerialNo, 10, 64); err == nil && n > 0 {
				sns[uint(n)] = struct{}{}
			}
		}
	}
	orders, err := a.store.FindMerchantOrdersForLogistics(
		merchant.ID,
		stringKeys(merchantOrders),
		stringKeys(orderIDs),
		stringKeys(providerRefs),
		uintKeys(sns),
	)
	if err != nil {
		return nil, err
	}
	matcher := newLogisticsOrderMatcher(orders)

	now := time.Now()
	items := make([]model.LogisticsOrder, 0, len(rows))
	matched := 0
	for _, row := range rows {
		item := model.LogisticsOrder{
			MerchantID:  merchant.ID,
			SerialNo:    row.SerialNo,
			OrderNo:     row.OrderNo,
			TrackingNo:  row.TrackingNo,
			Carrier:     row.Carrier,
			CarrierCode: row.CarrierCode,
			Status:      model.LogisticsStatusPending,
			CreatedBy:   operator,
			UpdatedBy:   operator,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if order := matcher.match(row); order != nil {
			matched++
			item.PaymentOrderID = order.ID
			item.ChannelAccountID = order.ChannelAccountID
			item.Email = strings.TrimSpace(order.CustomerEmail)
			if logisticsOrderPaid(order.Status) {
				paidAt := order.UpdatedAt
				item.PaidAt = &paidAt
			}
		}
		items = append(items, item)
	}
	if err := a.store.CreateLogisticsOrders(items); err != nil {
		return nil, err
	}
	return &LogisticsImportResult{Imported: len(items), Matched: matched}, nil
}

func logisticsOrderPaid(status model.OrderStatus) bool {
	switch status {
	case model.OrderStatusPaid, model.OrderStatusRefunding, model.OrderStatusRefunded:
		return true
	}
	return false
}

func (a *App) UpdateLogisticsOrderStatus(ids []uint, status, operator string) (int64, error) {
	if len(ids) == 0 {
		return 0, errors.New("请先勾选记录")
	}
	switch status {
	case model.LogisticsStatusPending, model.LogisticsStatusSuccess, model.LogisticsStatusFailed, model.LogisticsStatusCancelled:
	default:
		return 0, errors.New("无效的状态")
	}
	return a.store.UpdateLogisticsOrderStatus(ids, status, operator)
}

type logisticsOrderMatcher struct {
	byID            map[string]*model.Order
	bySN            map[uint]*model.Order
	byProviderRef   map[string]*model.Order
	byMerchantOrder map[string]*model.Order
}

func newLogisticsOrderMatcher(orders []model.Order) *logisticsOrderMatcher {
	m := &logisticsOrderMatcher{
		byID:            map[string]*model.Order{},
		bySN:            map[uint]*model.Order{},
		byProviderRef:   map[string]*model.Order{},
		byMerchantOrder: map[string]*model.Order{},
	}
	for i := range orders {
		order := &orders[i]
		m.byID[order.ID] = order
		if order.SN > 0 {
			m.bySN[order.SN] = order
		}
		if ref := strings.TrimSpace(order.ProviderRef); ref != "" {
			if _, ok := m.byProviderRef[ref]; !ok {
				m.byProviderRef[ref] = order
			}
		}
		key := strings.TrimSpace(order.MerchantOrder)
		if key == "" {
			continue
		}
		prev, ok := m.byMerchantOrder[key]
		if !ok {
			m.byMerchantOrder[key] = order
			continue
		}
		// 已按创建时间倒序；同订单号优先已支付的那笔。
		if !logisticsOrderPaid(prev.Status) && logisticsOrderPaid(order.Status) {
			m.byMerchantOrder[key] = order
		}
	}
	return m
}

func (m *logisticsOrderMatcher) match(row logisticsImportRow) *model.Order {
	byOrder := m.byMerchantOrder[row.OrderNo]
	if byOrder == nil {
		byOrder = m.byID[row.OrderNo]
	}
	serial := m.serialOrder(row.SerialNo)
	if serial != nil {
		if row.OrderNo == "" || serial.MerchantOrder == row.OrderNo || serial.ID == row.OrderNo {
			return serial
		}
	}
	return byOrder
}

func (m *logisticsOrderMatcher) serialOrder(serial string) *model.Order {
	serial = strings.TrimSpace(serial)
	if serial == "" {
		return nil
	}
	if order := m.byID[serial]; order != nil {
		return order
	}
	if order := m.byProviderRef[serial]; order != nil {
		return order
	}
	if n, err := strconv.ParseUint(serial, 10, 64); err == nil && n > 0 {
		return m.bySN[uint(n)]
	}
	return nil
}

func stringKeys(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		if k != "" {
			out = append(out, k)
		}
	}
	return out
}

func uintKeys(set map[uint]struct{}) []uint {
	out := make([]uint, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	return out
}
