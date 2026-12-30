package service

import (
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"net/smtp"
	"strings"
	"sync"
	"time"

	"paymentcenter/internal/model"
	"paymentcenter/internal/store"
)

var (
	ErrEmailServerNotFound   = errors.New("email server not found")
	ErrEmailTemplateNotFound = errors.New("email template not found")
	ErrEmailInvalid          = errors.New("email invalid")
)

type EmailServerItem struct {
	ID            uint   `json:"id"`
	Name          string `json:"name"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	Encryption    string `json:"encryption"`
	Username      string `json:"username"`
	Password      string `json:"password"`
	FromName      string `json:"fromName"`
	FromEmail     string `json:"fromEmail"`
	Enabled       bool   `json:"enabled"`
	DailyLimit    int    `json:"dailyLimit"`
	SentToday     int    `json:"sentToday"`
	LastRecipient string `json:"lastRecipient"`
	UpdatedAt     string `json:"updatedAt"`
}

type EmailServerSaveRequest struct {
	Name       string `json:"name"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Encryption string `json:"encryption"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	FromName   string `json:"fromName"`
	FromEmail  string `json:"fromEmail"`
	Enabled    *bool  `json:"enabled"`
	DailyLimit *int   `json:"dailyLimit"`
}

type EmailTemplateItem struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	Code      string `json:"code"`
	Subject   string `json:"subject"`
	Content   string `json:"content"`
	Enabled   bool   `json:"enabled"`
	UpdatedAt string `json:"updatedAt"`
}

type EmailTemplateSaveRequest struct {
	Name    string `json:"name"`
	Code    string `json:"code"`
	Subject string `json:"subject"`
	Content string `json:"content"`
	Enabled *bool  `json:"enabled"`
}

type EmailSendRecordItem struct {
	ID           uint   `json:"id"`
	Merchant     string `json:"merchant"`
	OrderNo      string `json:"orderNo"`
	To           string `json:"to"`
	Template     string `json:"template"`
	Subject      string `json:"subject"`
	ServerName   string `json:"serverName"`
	Status       string `json:"status"`
	ErrorMessage string `json:"errorMessage,omitempty"`
	SentAt       string `json:"sentAt"`
}

type EmailSendRecordQuery struct {
	Merchant string
	OrderNo  string
	Email    string
	Status   string
}

var emailSendMu sync.Mutex

func (a *App) EnsureEmailDefaults() error {
	n, err := a.store.CountEmailServers()
	if err != nil {
		return err
	}
	if n == 0 {
		now := time.Now()
		seeds := []model.EmailServer{
			{
				Name:       "worvix 发信",
				Host:       "ssl://smtpdm-ap-southeast-1.aliyun.com",
				Port:       465,
				Encryption: "ssl",
				Username:   "noreply@email.worvixglobal.com",
				Password:   "JmhgaqJkICWif",
				FromName:   "worvix",
				FromEmail:  "noreply@email.worvixglobal.com",
				Enabled:    true,
				DailyLimit: 8000,
				CreatedAt:  now,
				UpdatedAt:  now,
			},
			{
				Name:       "stridewise 发信",
				Host:       "ssl://smtpdm-ap-southeast-1.aliyun.com",
				Port:       465,
				Encryption: "ssl",
				Username:   "noreply@email.stridewisetrading.com",
				Password:   "JmGhgaqJkicwif",
				FromName:   "stridewise",
				FromEmail:  "noreply@email.stridewisetrading.com",
				Enabled:    true,
				DailyLimit: 8000,
				CreatedAt:  now,
				UpdatedAt:  now,
			},
		}
		for i := range seeds {
			if err := a.store.CreateEmailServer(&seeds[i]); err != nil {
				return err
			}
		}
	}

	tn, err := a.store.CountEmailTemplates()
	if err != nil {
		return err
	}
	if tn == 0 {
		now := time.Now()
		return a.store.CreateEmailTemplate(&model.EmailTemplate{
			Name:      "支付成功确认",
			Code:      model.EmailTemplateOrderPaid,
			Subject:   "您的订单 {{orderNo}} 已支付成功",
			Content:   "您好 {{customerName}}，\n\n您的订单 {{orderNo}} 已支付成功。\n金额：{{amount}}\n商户：{{merchantName}}\n\n感谢您的购买。",
			Enabled:   true,
			CreatedAt: now,
			UpdatedAt: now,
		})
	}
	return nil
}

func (a *App) ListEmailServers() ([]EmailServerItem, error) {
	list, err := a.store.ListEmailServers()
	if err != nil {
		return nil, err
	}
	today := time.Now().Format("2006-01-02")
	out := make([]EmailServerItem, 0, len(list))
	for _, item := range list {
		out = append(out, toEmailServerItem(resetEmailServerDay(item, today)))
	}
	return out, nil
}

func (a *App) CreateEmailServer(req EmailServerSaveRequest) (*EmailServerItem, error) {
	item, err := buildEmailServer(req, nil)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	item.CreatedAt = now
	item.UpdatedAt = now
	if err := a.store.CreateEmailServer(item); err != nil {
		return nil, err
	}
	dto := toEmailServerItem(*item)
	return &dto, nil
}

func (a *App) UpdateEmailServer(id uint, req EmailServerSaveRequest) (*EmailServerItem, error) {
	current, err := a.store.GetEmailServerByID(id)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrEmailServerNotFound
		}
		return nil, err
	}
	fromEmail := strings.TrimSpace(req.FromEmail)
	username := strings.TrimSpace(req.Username)
	fromEmailUnchanged := strings.EqualFold(fromEmail, current.FromEmail)
	fromEmailWasSameAsAccount := strings.EqualFold(current.FromEmail, current.Username)
	usernameChanged := !strings.EqualFold(username, current.Username)
	if fromEmail == "" || (fromEmailUnchanged && fromEmailWasSameAsAccount && usernameChanged) {
		req.FromEmail = username
	}
	item, err := buildEmailServer(req, current)
	if err != nil {
		return nil, err
	}
	item.ID = current.ID
	item.SentToday = current.SentToday
	item.SentDate = current.SentDate
	item.LastRecipient = current.LastRecipient
	item.CreatedAt = current.CreatedAt
	item.UpdatedAt = time.Now()
	if err := a.store.SaveEmailServer(item); err != nil {
		return nil, err
	}
	dto := toEmailServerItem(*item)
	return &dto, nil
}

func (a *App) SetEmailServerEnabled(id uint, enabled bool) (*EmailServerItem, error) {
	item, err := a.store.GetEmailServerByID(id)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrEmailServerNotFound
		}
		return nil, err
	}
	item.Enabled = enabled
	item.UpdatedAt = time.Now()
	if err := a.store.SaveEmailServer(item); err != nil {
		return nil, err
	}
	dto := toEmailServerItem(*item)
	return &dto, nil
}

func (a *App) DeleteEmailServer(id uint) error {
	if err := a.store.DeleteEmailServer(id); err != nil {
		if isNotFound(err) {
			return ErrEmailServerNotFound
		}
		return err
	}
	return nil
}

func (a *App) SendEmailServerTest(id uint, to string) error {
	to = strings.TrimSpace(to)
	if !looksLikeEmail(to) {
		return fmt.Errorf("%w: 请填写正确的收件人邮箱", ErrEmailInvalid)
	}
	server, err := a.store.GetEmailServerByID(id)
	if err != nil {
		if isNotFound(err) {
			return ErrEmailServerNotFound
		}
		return err
	}
	subject := "支付后台测试邮件"
	body := "这是一封来自支付后台的测试邮件，用来确认这台发信服务器可以正常发出。"
	sendErr := sendSMTPMail(*server, to, subject, body)
	status := model.EmailRecordSuccess
	errMsg := ""
	if sendErr != nil {
		status = model.EmailRecordFailed
		errMsg = sendErr.Error()
	} else {
		a.markEmailServerSent(server, to)
	}
	_ = a.store.CreateEmailSendRecord(&model.EmailSendRecord{
		ToEmail:      to,
		TemplateCode: "test",
		TemplateName: "测试邮件",
		Subject:      subject,
		ServerID:     server.ID,
		ServerName:   server.Name,
		Status:       status,
		ErrorMessage: errMsg,
		CreatedAt:    time.Now(),
	})
	return sendErr
}

func (a *App) CreateEmailTemplate(req EmailTemplateSaveRequest) (*EmailTemplateItem, error) {
	name := strings.TrimSpace(req.Name)
	code := strings.TrimSpace(req.Code)
	subject := strings.TrimSpace(req.Subject)
	content := strings.TrimSpace(req.Content)
	if name == "" || code == "" || subject == "" || content == "" {
		return nil, fmt.Errorf("%w: 模板名称、编码、标题和内容不能为空", ErrEmailInvalid)
	}
	if _, err := a.store.FindEmailTemplateByCode(code); err == nil {
		return nil, fmt.Errorf("%w: 模板编码已存在", ErrEmailInvalid)
	} else if !isNotFound(err) {
		return nil, err
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	now := time.Now()
	item := &model.EmailTemplate{
		Name:      name,
		Code:      code,
		Subject:   subject,
		Content:   req.Content,
		Enabled:   enabled,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := a.store.CreateEmailTemplate(item); err != nil {
		return nil, err
	}
	dto := toEmailTemplateItem(*item)
	return &dto, nil
}

func (a *App) ListEmailTemplates() ([]EmailTemplateItem, error) {
	list, err := a.store.ListEmailTemplates()
	if err != nil {
		return nil, err
	}
	out := make([]EmailTemplateItem, 0, len(list))
	for _, item := range list {
		out = append(out, toEmailTemplateItem(item))
	}
	return out, nil
}

func (a *App) UpdateEmailTemplate(id uint, req EmailTemplateSaveRequest) (*EmailTemplateItem, error) {
	item, err := a.store.GetEmailTemplateByID(id)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrEmailTemplateNotFound
		}
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	subject := strings.TrimSpace(req.Subject)
	if name == "" || subject == "" || strings.TrimSpace(req.Content) == "" {
		return nil, fmt.Errorf("%w: 模板名称、标题和内容不能为空", ErrEmailInvalid)
	}
	item.Name = name
	item.Subject = subject
	item.Content = req.Content
	if req.Enabled != nil {
		item.Enabled = *req.Enabled
	}
	item.UpdatedAt = time.Now()
	if err := a.store.SaveEmailTemplate(item); err != nil {
		return nil, err
	}
	dto := toEmailTemplateItem(*item)
	return &dto, nil
}

func (a *App) DeleteEmailTemplate(id uint) error {
	if err := a.store.DeleteEmailTemplate(id); err != nil {
		if isNotFound(err) {
			return ErrEmailTemplateNotFound
		}
		return err
	}
	return nil
}

func (a *App) SetEmailTemplateEnabled(id uint, enabled bool) (*EmailTemplateItem, error) {
	item, err := a.store.GetEmailTemplateByID(id)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrEmailTemplateNotFound
		}
		return nil, err
	}
	item.Enabled = enabled
	item.UpdatedAt = time.Now()
	if err := a.store.SaveEmailTemplate(item); err != nil {
		return nil, err
	}
	dto := toEmailTemplateItem(*item)
	return &dto, nil
}

func (a *App) ListEmailSendRecords(q EmailSendRecordQuery) ([]EmailSendRecordItem, error) {
	list, err := a.store.ListEmailSendRecords(store.EmailSendRecordFilter{
		Merchant: strings.TrimSpace(q.Merchant),
		OrderNo:  strings.TrimSpace(q.OrderNo),
		Email:    strings.TrimSpace(q.Email),
		Status:   strings.TrimSpace(q.Status),
	})
	if err != nil {
		return nil, err
	}
	out := make([]EmailSendRecordItem, 0, len(list))
	for _, item := range list {
		out = append(out, EmailSendRecordItem{
			ID:           item.ID,
			Merchant:     item.Merchant,
			OrderNo:      firstNonEmpty(item.OrderNo, item.OrderID),
			To:           item.ToEmail,
			Template:     item.TemplateName,
			Subject:      item.Subject,
			ServerName:   item.ServerName,
			Status:       item.Status,
			ErrorMessage: item.ErrorMessage,
			SentAt:       item.CreatedAt.Format("2006-01-02 15:04:05"),
		})
	}
	return out, nil
}

// scheduleMerchantConfirmEmail 订单首次变为已支付后，按商户开关给客户发确认邮件。
func (a *App) scheduleMerchantConfirmEmail(orderID string) {
	if strings.TrimSpace(orderID) == "" {
		return
	}
	go a.sendMerchantConfirmEmail(orderID)
}

func (a *App) sendMerchantConfirmEmail(orderID string) {
	emailSendMu.Lock()
	defer emailSendMu.Unlock()

	order, err := a.store.GetOrder(orderID)
	if err != nil || order == nil || order.Status != model.OrderStatusPaid {
		return
	}
	if order.Held {
		a.appendOrderLogFromOrder(order, model.OrderLogTypeRecord, "扣单订单未发送确认邮件")
		return
	}
	if order.MerchantID == 0 {
		return
	}
	merchant, err := a.store.GetMerchantByID(order.MerchantID)
	if err != nil || merchant == nil || !merchant.ConfirmEmail {
		return
	}
	to := strings.TrimSpace(order.CustomerEmail)
	if !looksLikeEmail(to) {
		a.appendOrderLogFromOrder(order, model.OrderLogTypeRecord, "商户已开确认邮件，但订单没有有效客户邮箱，未发送")
		return
	}
	sent, err := a.store.HasSuccessfulOrderEmail(order.ID)
	if err != nil || sent {
		return
	}
	tpl, err := a.pickEmailTemplateForSend()
	if err != nil || tpl == nil {
		return
	}

	vars := map[string]string{
		"customerName": firstNonEmpty(order.CustomerName, "客户"),
		"orderNo":      firstNonEmpty(order.MerchantOrder, order.ID),
		"amount":       formatOrderAmount(order.Amount, order.Currency),
		"currency":     order.Currency,
		"merchantName": merchant.Name,
	}
	subject := renderEmailTemplate(tpl.Subject, vars)
	body := renderEmailTemplate(tpl.Content, vars)

	servers, err := a.pickEmailServersForSend()
	if err != nil || len(servers) == 0 {
		_ = a.store.CreateEmailSendRecord(&model.EmailSendRecord{
			MerchantID:   merchant.ID,
			Merchant:     merchant.Account,
			OrderID:      order.ID,
			OrderNo:      firstNonEmpty(order.MerchantOrder, order.ID),
			ToEmail:      to,
			TemplateCode: tpl.Code,
			TemplateName: tpl.Name,
			Subject:      subject,
			Status:       model.EmailRecordFailed,
			ErrorMessage: "没有可用的发信服务器",
			CreatedAt:    time.Now(),
		})
		a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog, "确认邮件发送失败: 没有可用的发信服务器")
		return
	}

	var lastErr error
	for i := range servers {
		server := servers[i]
		lastErr = sendSMTPMail(server, to, subject, body)
		if lastErr == nil {
			a.markEmailServerSent(&server, to)
			_ = a.store.CreateEmailSendRecord(&model.EmailSendRecord{
				MerchantID:   merchant.ID,
				Merchant:     merchant.Account,
				OrderID:      order.ID,
				OrderNo:      firstNonEmpty(order.MerchantOrder, order.ID),
				ToEmail:      to,
				TemplateCode: tpl.Code,
				TemplateName: tpl.Name,
				Subject:      subject,
				ServerID:     server.ID,
				ServerName:   server.Name,
				Status:       model.EmailRecordSuccess,
				CreatedAt:    time.Now(),
			})
			a.appendOrderLogFromOrder(order, model.OrderLogTypeRecord, "确认邮件已发送至 "+to+"，服务器 "+server.Name)
			return
		}
		_ = a.store.CreateEmailSendRecord(&model.EmailSendRecord{
			MerchantID:   merchant.ID,
			Merchant:     merchant.Account,
			OrderID:      order.ID,
			OrderNo:      firstNonEmpty(order.MerchantOrder, order.ID),
			ToEmail:      to,
			TemplateCode: tpl.Code,
			TemplateName: tpl.Name,
			Subject:      subject,
			ServerID:     server.ID,
			ServerName:   server.Name,
			Status:       model.EmailRecordFailed,
			ErrorMessage: lastErr.Error(),
			CreatedAt:    time.Now(),
		})
	}
	if lastErr != nil {
		a.appendOrderLogFromOrder(order, model.OrderLogTypeFailLog, "确认邮件发送失败: "+lastErr.Error())
	}
}

func (a *App) pickEmailTemplateForSend() (*model.EmailTemplate, error) {
	list, err := a.store.ListEnabledEmailTemplates()
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	rand.Shuffle(len(list), func(i, j int) {
		list[i], list[j] = list[j], list[i]
	})
	return &list[0], nil
}

func (a *App) pickEmailServersForSend() ([]model.EmailServer, error) {
	list, err := a.store.ListEnabledEmailServers()
	if err != nil {
		return nil, err
	}
	today := time.Now().Format("2006-01-02")
	ready := make([]model.EmailServer, 0, len(list))
	for _, item := range list {
		item = resetEmailServerDay(item, today)
		if item.DailyLimit > 0 && item.SentToday >= item.DailyLimit {
			continue
		}
		ready = append(ready, item)
	}
	rand.Shuffle(len(ready), func(i, j int) {
		ready[i], ready[j] = ready[j], ready[i]
	})
	return ready, nil
}

func (a *App) markEmailServerSent(server *model.EmailServer, to string) {
	if server == nil {
		return
	}
	today := time.Now().Format("2006-01-02")
	current, err := a.store.GetEmailServerByID(server.ID)
	if err != nil {
		return
	}
	*current = resetEmailServerDay(*current, today)
	current.SentToday++
	current.SentDate = today
	current.LastRecipient = to
	current.UpdatedAt = time.Now()
	_ = a.store.SaveEmailServer(current)
}

func buildEmailServer(req EmailServerSaveRequest, current *model.EmailServer) (*model.EmailServer, error) {
	host := strings.TrimSpace(req.Host)
	username := strings.TrimSpace(req.Username)
	fromEmail := strings.TrimSpace(req.FromEmail)
	if fromEmail == "" {
		fromEmail = username
	}
	if host == "" || username == "" || fromEmail == "" {
		return nil, fmt.Errorf("%w: 请填写 SMTP 主机、账户和发件人邮箱", ErrEmailInvalid)
	}
	if !looksLikeEmail(fromEmail) {
		return nil, fmt.Errorf("%w: 发件人邮箱格式不正确", ErrEmailInvalid)
	}
	port := req.Port
	if port <= 0 {
		port = 465
	}
	encryption := strings.ToLower(strings.TrimSpace(req.Encryption))
	if encryption == "" {
		encryption = "ssl"
	}
	if encryption != "ssl" && encryption != "tls" && encryption != "none" {
		return nil, fmt.Errorf("%w: 加密方式无效", ErrEmailInvalid)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = username
	}
	password := req.Password
	if current != nil && strings.TrimSpace(password) == "" {
		password = current.Password
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	} else if current != nil {
		enabled = current.Enabled
	}
	dailyLimit := 8000
	if req.DailyLimit != nil {
		dailyLimit = *req.DailyLimit
	} else if current != nil {
		dailyLimit = current.DailyLimit
	}
	if dailyLimit < 0 {
		dailyLimit = 0
	}
	return &model.EmailServer{
		Name:       name,
		Host:       host,
		Port:       port,
		Encryption: encryption,
		Username:   username,
		Password:   password,
		FromName:   strings.TrimSpace(req.FromName),
		FromEmail:  fromEmail,
		Enabled:    enabled,
		DailyLimit: dailyLimit,
	}, nil
}

func toEmailServerItem(item model.EmailServer) EmailServerItem {
	return EmailServerItem{
		ID:            item.ID,
		Name:          item.Name,
		Host:          item.Host,
		Port:          item.Port,
		Encryption:    item.Encryption,
		Username:      item.Username,
		Password:      item.Password,
		FromName:      item.FromName,
		FromEmail:     item.FromEmail,
		Enabled:       item.Enabled,
		DailyLimit:    item.DailyLimit,
		SentToday:     item.SentToday,
		LastRecipient: item.LastRecipient,
		UpdatedAt:     item.UpdatedAt.Format("2006-01-02 15:04:05"),
	}
}

func toEmailTemplateItem(item model.EmailTemplate) EmailTemplateItem {
	return EmailTemplateItem{
		ID:        item.ID,
		Name:      item.Name,
		Code:      item.Code,
		Subject:   item.Subject,
		Content:   item.Content,
		Enabled:   item.Enabled,
		UpdatedAt: item.UpdatedAt.Format("2006-01-02 15:04:05"),
	}
}

func resetEmailServerDay(item model.EmailServer, today string) model.EmailServer {
	if item.SentDate != today {
		item.SentToday = 0
		item.SentDate = today
	}
	return item
}

func renderEmailTemplate(text string, vars map[string]string) string {
	out := text
	for key, value := range vars {
		out = strings.ReplaceAll(out, "{{"+key+"}}", value)
	}
	return out
}

func looksLikeEmail(value string) bool {
	value = strings.TrimSpace(value)
	at := strings.Index(value, "@")
	if at <= 0 || at != strings.LastIndex(value, "@") {
		return false
	}
	dot := strings.LastIndex(value, ".")
	return dot > at+1 && dot < len(value)-1
}

func smtpHostName(host string) string {
	host = strings.TrimSpace(host)
	host = strings.TrimPrefix(host, "ssl://")
	host = strings.TrimPrefix(host, "ssl:/")
	host = strings.TrimPrefix(host, "tls://")
	host = strings.TrimPrefix(host, "tls:/")
	host = strings.TrimPrefix(host, "smtp://")
	return host
}

func sendSMTPMail(server model.EmailServer, to, subject, body string) error {
	host := smtpHostName(server.Host)
	if host == "" {
		return errors.New("SMTP 主机为空")
	}
	port := server.Port
	if port <= 0 {
		port = 465
	}
	fromEmail := firstNonEmpty(server.FromEmail, server.Username)
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	msg := buildEmailMessage(server.FromName, fromEmail, to, subject, body)
	auth := smtp.PlainAuth("", server.Username, server.Password, host)

	encryption := strings.ToLower(strings.TrimSpace(server.Encryption))
	if encryption == "ssl" || (encryption == "" && port == 465) {
		return sendSMTPOverTLS(addr, host, auth, fromEmail, to, msg)
	}

	conn, err := net.DialTimeout("tcp", addr, 15*time.Second)
	if err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer client.Close()
	if encryption == "tls" {
		if err := client.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if server.Username != "" {
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err := client.Mail(fromEmail); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func sendSMTPOverTLS(addr, host string, auth smtp.Auth, fromEmail, to string, msg []byte) error {
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	conn, err := tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{ServerName: host})
	if err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer client.Close()
	if auth != nil {
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err := client.Mail(fromEmail); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func buildEmailMessage(fromName, fromEmail, to, subject, body string) []byte {
	from := fromEmail
	if strings.TrimSpace(fromName) != "" {
		from = fmt.Sprintf("%s <%s>", encodeEmailHeader(fromName), fromEmail)
	}
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: " + encodeEmailHeader(subject) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n")
	b.WriteString("\r\n")
	b.WriteString(base64.StdEncoding.EncodeToString([]byte(body)))
	return []byte(b.String())
}

func encodeEmailHeader(value string) string {
	if value == "" {
		return ""
	}
	for _, r := range value {
		if r > 127 {
			return "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(value)) + "?="
		}
	}
	return value
}
