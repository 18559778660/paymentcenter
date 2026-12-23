package store

import (
	"gorm.io/gorm"

	"paymentcenter/internal/model"
)

// LogisticsOrderListFilter 物流单筛选。
type LogisticsOrderListFilter struct {
	MerchantID       uint
	OrderNo          string
	TrackingNo       string
	Email            string
	ChannelAccountID uint
	Status           string
	CreatedFrom      string
	CreatedTo        string
	PaidFrom         string
	PaidTo           string
}

func (s *MySQLStore) CreateLogisticsOrders(items []model.LogisticsOrder) error {
	if len(items) == 0 {
		return nil
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		return tx.CreateInBatches(items, 200).Error
	})
}

func (s *MySQLStore) ListLogisticsOrders(filter LogisticsOrderListFilter) ([]model.LogisticsOrder, error) {
	q := s.db.Model(&model.LogisticsOrder{})
	if filter.MerchantID > 0 {
		q = q.Where("merchant_id = ?", filter.MerchantID)
	}
	if filter.OrderNo != "" {
		like := "%" + filter.OrderNo + "%"
		q = q.Where("order_no LIKE ? OR serial_no LIKE ?", like, like)
	}
	if filter.TrackingNo != "" {
		q = q.Where("tracking_no LIKE ?", "%"+filter.TrackingNo+"%")
	}
	if filter.Email != "" {
		q = q.Where("email LIKE ?", "%"+filter.Email+"%")
	}
	if filter.ChannelAccountID > 0 {
		q = q.Where("channel_account_id = ?", filter.ChannelAccountID)
	}
	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}
	if filter.CreatedFrom != "" {
		q = q.Where("created_at >= ?", filter.CreatedFrom)
	}
	if filter.CreatedTo != "" {
		q = q.Where("created_at <= ?", filter.CreatedTo)
	}
	if filter.PaidFrom != "" {
		q = q.Where("paid_at >= ?", filter.PaidFrom)
	}
	if filter.PaidTo != "" {
		q = q.Where("paid_at <= ?", filter.PaidTo)
	}
	var list []model.LogisticsOrder
	err := q.Order("id DESC").Limit(2000).Find(&list).Error
	return list, err
}

func (s *MySQLStore) UpdateLogisticsOrderStatus(ids []uint, status, operator string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	tx := s.db.Model(&model.LogisticsOrder{}).Where("id IN ?", ids).Updates(map[string]interface{}{
		"status":     status,
		"updated_by": operator,
	})
	return tx.RowsAffected, tx.Error
}

// FindMerchantOrdersForLogistics 查出某商户下可能对应导入行的支付订单。
func (s *MySQLStore) FindMerchantOrdersForLogistics(merchantID uint, merchantOrders, orderIDs, providerRefs []string, sns []uint) ([]model.Order, error) {
	if merchantID == 0 {
		return nil, nil
	}
	cond := s.db.Session(&gorm.Session{NewDB: true})
	added := false
	if len(merchantOrders) > 0 {
		cond = cond.Or("merchant_order IN ?", merchantOrders)
		added = true
	}
	if len(orderIDs) > 0 {
		cond = cond.Or("id IN ?", orderIDs)
		added = true
	}
	if len(providerRefs) > 0 {
		cond = cond.Or("provider_ref IN ?", providerRefs)
		added = true
	}
	if len(sns) > 0 {
		cond = cond.Or("sn IN ?", sns)
		added = true
	}
	if !added {
		return nil, nil
	}
	var list []model.Order
	err := s.db.Model(&model.Order{}).
		Select("id, sn, merchant_order, merchant_id, channel_account_id, provider_ref, status, customer_email, created_at, updated_at").
		Where("merchant_id = ?", merchantID).
		Where(cond).
		Order("created_at DESC").
		Find(&list).Error
	return list, err
}
