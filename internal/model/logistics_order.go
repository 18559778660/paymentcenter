package model

import "time"

const (
	LogisticsStatusPending   = "pending"   // 待提交
	LogisticsStatusSuccess   = "success"   // 更新成功
	LogisticsStatusFailed    = "failed"    // 更新失败
	LogisticsStatusCancelled = "cancelled" // 已撤销
)

// LogisticsOrder 模型层：手动导入的物流单，对应 logistics_orders 表。
type LogisticsOrder struct {
	ID               uint       `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	MerchantID       uint       `gorm:"column:merchant_id;not null;index" json:"merchant_id"`                                       // 导入时选择的商户
	SerialNo         string     `gorm:"column:serial_no;type:varchar(128);not null;default:'';index" json:"serial_no"`              // 模板「流水号」
	OrderNo          string     `gorm:"column:order_no;type:varchar(128);not null;index" json:"order_no"`                           // 模板「订单号」
	TrackingNo       string     `gorm:"column:tracking_no;type:varchar(128);not null;index" json:"tracking_no"`                     // 模板「物流单号」
	Carrier          string     `gorm:"column:carrier;type:varchar(255);not null;default:''" json:"carrier"`                        // 模板「物流公司」
	CarrierCode      string     `gorm:"column:carrier_code;type:varchar(64);not null;default:''" json:"carrier_code"`               // 模板「物流公司编码」
	PaymentOrderID   string     `gorm:"column:payment_order_id;type:varchar(64);not null;default:'';index" json:"payment_order_id"` // 匹配到的支付中心订单
	ChannelAccountID uint       `gorm:"column:channel_account_id;not null;default:0;index" json:"channel_account_id"`               // 匹配订单的收款通道账号，0 表示未匹配
	Email            string     `gorm:"column:email;type:varchar(191);not null;default:''" json:"email"`                            // 匹配订单的客户邮箱
	PaidAt           *time.Time `gorm:"column:paid_at" json:"paid_at"`                                                              // 匹配订单的支付时间
	Status           string     `gorm:"column:status;type:varchar(32);not null;default:'pending';index" json:"status"`
	CreatedBy        string     `gorm:"column:created_by;type:varchar(64);not null;default:''" json:"created_by"`
	UpdatedBy        string     `gorm:"column:updated_by;type:varchar(64);not null;default:''" json:"updated_by"`
	CreatedAt        time.Time  `gorm:"column:created_at;index" json:"created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

func (LogisticsOrder) TableName() string {
	return "logistics_orders"
}
