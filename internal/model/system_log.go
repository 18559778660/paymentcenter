package model

import "time"

const (
	SystemLogActionSaaSSetup    = "saas_setup"
	SystemLogActionSaaSWebhook  = "saas_webhook"
	SystemLogActionShellDeploy  = "shell_deploy"
	SystemLogActionShellWebhook = "shell_webhook"
	SystemLogActionGatewayPay     = "gateway_pay"
	SystemLogActionGatewayHop     = "gateway_hop"
	SystemLogActionSiteAAutoAudit = "site_a_auto_audit"
	SystemLogActionOrderRefund    = "order_refund"
	SystemLogActionOrderFee       = "order_fee"
	SystemLogKindUpdateCode     = "update_code"
	SystemLogKindGatewayPay     = "gateway_pay"
	SystemLogKindOrderRefund    = "order_refund"
	SystemLogKindOrderFee       = "order_fee"
	SystemLogRetentionDays      = 14
)

// SystemLogActionsByKind 类型筛选用的动作列表。
func SystemLogActionsByKind(kind string) []string {
	switch kind {
	case SystemLogKindUpdateCode:
		return []string{
			SystemLogActionSaaSSetup,
			SystemLogActionSaaSWebhook,
			SystemLogActionShellDeploy,
			SystemLogActionShellWebhook,
		}
	case SystemLogKindGatewayPay:
		return []string{SystemLogActionGatewayPay, SystemLogActionGatewayHop, SystemLogActionSiteAAutoAudit}
	case SystemLogKindOrderRefund:
		return []string{SystemLogActionOrderRefund}
	case SystemLogKindOrderFee:
		return []string{SystemLogActionOrderFee}
	default:
		return nil
	}
}

// SystemLog 后台请求日志：更新代码、网关建单/hop、退款、手续费。
type SystemLog struct {
	ID        uint      `gorm:"column:id;primaryKey;autoIncrement;comment:日志ID" json:"id"`
	SiteBID   uint      `gorm:"column:site_b_id;not null;default:0;index;comment:B站ID" json:"site_b_id"`
	Domain    string    `gorm:"column:domain;type:varchar(191);not null;default:'';index;comment:B站域名" json:"domain"`
	Action    string    `gorm:"column:action;type:varchar(32);not null;index;comment:动作" json:"action"`
	OK        bool      `gorm:"column:ok;not null;default:0;index;comment:是否成功" json:"ok"`
	Target    string    `gorm:"column:target;type:varchar(512);not null;default:'';comment:请求地址" json:"target"`
	Request   string    `gorm:"column:request;type:text;comment:请求体" json:"request"`
	Response  string    `gorm:"column:response;type:text;comment:响应体" json:"response"`
	Message   string    `gorm:"column:message;type:varchar(512);not null;default:'';comment:摘要" json:"message"`
	CreatedBy string    `gorm:"column:created_by;type:varchar(64);not null;default:'';comment:操作人" json:"created_by"`
	CreatedAt time.Time `gorm:"column:created_at;index;comment:时间" json:"created_at"`
}

func (SystemLog) TableName() string {
	return "system_logs"
}
