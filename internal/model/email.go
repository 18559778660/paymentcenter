package model

import "time"

const (
	EmailTemplateOrderPaid = "order_paid"
	EmailRecordSuccess     = "success"
	EmailRecordFailed      = "failed"
)

// EmailServer 发信 SMTP 服务器。
type EmailServer struct {
	ID            uint      `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Name          string    `gorm:"column:name;type:varchar(128);not null;default:''" json:"name"`
	Host          string    `gorm:"column:host;type:varchar(191);not null" json:"host"`
	Port          int       `gorm:"column:port;not null;default:465" json:"port"`
	Encryption    string    `gorm:"column:encryption;type:varchar(16);not null;default:'ssl'" json:"encryption"`
	Username      string    `gorm:"column:username;type:varchar(191);not null;default:''" json:"username"`
	Password      string    `gorm:"column:password;type:varchar(255);not null;default:''" json:"password"`
	FromName      string    `gorm:"column:from_name;type:varchar(128);not null;default:''" json:"from_name"`
	FromEmail     string    `gorm:"column:from_email;type:varchar(191);not null;default:''" json:"from_email"`
	Enabled       bool      `gorm:"column:enabled;not null" json:"enabled"`
	DailyLimit    int       `gorm:"column:daily_limit;not null;default:8000" json:"daily_limit"`
	SentToday     int       `gorm:"column:sent_today;not null;default:0" json:"sent_today"`
	SentDate      string    `gorm:"column:sent_date;type:varchar(16);not null;default:''" json:"sent_date"`
	LastRecipient string    `gorm:"column:last_recipient;type:varchar(191);not null;default:''" json:"last_recipient"`
	CreatedAt     time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt     time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (EmailServer) TableName() string {
	return "email_servers"
}

// EmailTemplate 邮件模板。
type EmailTemplate struct {
	ID        uint      `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Name      string    `gorm:"column:name;type:varchar(128);not null" json:"name"`
	Code      string    `gorm:"column:code;type:varchar(64);not null;uniqueIndex" json:"code"`
	Subject   string    `gorm:"column:subject;type:varchar(255);not null" json:"subject"`
	Content   string    `gorm:"column:content;type:text;not null" json:"content"`
	Enabled   bool      `gorm:"column:enabled;not null" json:"enabled"`
	CreatedAt time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (EmailTemplate) TableName() string {
	return "email_templates"
}

// EmailSendRecord 发送记录。
type EmailSendRecord struct {
	ID           uint      `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	MerchantID   uint      `gorm:"column:merchant_id;not null;default:0;index" json:"merchant_id"`
	Merchant     string    `gorm:"column:merchant;type:varchar(64);not null;default:''" json:"merchant"`
	OrderID      string    `gorm:"column:order_id;type:varchar(64);not null;default:'';index" json:"order_id"`
	OrderNo      string    `gorm:"column:order_no;type:varchar(128);not null;default:''" json:"order_no"`
	ToEmail      string    `gorm:"column:to_email;type:varchar(191);not null;default:'';index" json:"to_email"`
	TemplateCode string    `gorm:"column:template_code;type:varchar(64);not null;default:''" json:"template_code"`
	TemplateName string    `gorm:"column:template_name;type:varchar(128);not null;default:''" json:"template_name"`
	Subject      string    `gorm:"column:subject;type:varchar(255);not null;default:''" json:"subject"`
	ServerID     uint      `gorm:"column:server_id;not null;default:0" json:"server_id"`
	ServerName   string    `gorm:"column:server_name;type:varchar(128);not null;default:''" json:"server_name"`
	Status       string    `gorm:"column:status;type:varchar(16);not null;default:'';index" json:"status"`
	ErrorMessage string    `gorm:"column:error_message;type:text" json:"error_message"`
	CreatedAt    time.Time `gorm:"column:created_at;index" json:"created_at"`
}

func (EmailSendRecord) TableName() string {
	return "email_send_records"
}
