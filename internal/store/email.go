package store

import (
	"paymentcenter/internal/model"
)

type EmailSendRecordFilter struct {
	Merchant string
	OrderNo  string
	Email    string
	Status   string
}

func (s *MySQLStore) CountEmailServers() (int64, error) {
	var n int64
	err := s.db.Model(&model.EmailServer{}).Count(&n).Error
	return n, err
}

func (s *MySQLStore) CreateEmailServer(item *model.EmailServer) error {
	return s.db.Create(item).Error
}

func (s *MySQLStore) SaveEmailServer(item *model.EmailServer) error {
	return s.db.Save(item).Error
}

func (s *MySQLStore) GetEmailServerByID(id uint) (*model.EmailServer, error) {
	var item model.EmailServer
	tx := s.db.Where("id = ?", id).Limit(1).Find(&item)
	if tx.Error != nil {
		return nil, tx.Error
	}
	if tx.RowsAffected == 0 {
		return nil, ErrNotFound
	}
	return &item, nil
}

func (s *MySQLStore) ListEmailServers() ([]model.EmailServer, error) {
	var list []model.EmailServer
	err := s.db.Order("id ASC").Find(&list).Error
	return list, err
}

func (s *MySQLStore) ListEnabledEmailServers() ([]model.EmailServer, error) {
	var list []model.EmailServer
	err := s.db.Where("enabled = ?", true).Order("id ASC").Find(&list).Error
	return list, err
}

func (s *MySQLStore) DeleteEmailServer(id uint) error {
	tx := s.db.Delete(&model.EmailServer{}, id)
	if tx.Error != nil {
		return tx.Error
	}
	if tx.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *MySQLStore) CountEmailTemplates() (int64, error) {
	var n int64
	err := s.db.Model(&model.EmailTemplate{}).Count(&n).Error
	return n, err
}

func (s *MySQLStore) CreateEmailTemplate(item *model.EmailTemplate) error {
	return s.db.Create(item).Error
}

func (s *MySQLStore) SaveEmailTemplate(item *model.EmailTemplate) error {
	return s.db.Save(item).Error
}

func (s *MySQLStore) DeleteEmailTemplate(id uint) error {
	tx := s.db.Delete(&model.EmailTemplate{}, id)
	if tx.Error != nil {
		return tx.Error
	}
	if tx.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *MySQLStore) GetEmailTemplateByID(id uint) (*model.EmailTemplate, error) {
	var item model.EmailTemplate
	tx := s.db.Where("id = ?", id).Limit(1).Find(&item)
	if tx.Error != nil {
		return nil, tx.Error
	}
	if tx.RowsAffected == 0 {
		return nil, ErrNotFound
	}
	return &item, nil
}

func (s *MySQLStore) FindEmailTemplateByCode(code string) (*model.EmailTemplate, error) {
	var item model.EmailTemplate
	tx := s.db.Where("code = ?", code).Limit(1).Find(&item)
	if tx.Error != nil {
		return nil, tx.Error
	}
	if tx.RowsAffected == 0 {
		return nil, ErrNotFound
	}
	return &item, nil
}

func (s *MySQLStore) ListEmailTemplates() ([]model.EmailTemplate, error) {
	var list []model.EmailTemplate
	err := s.db.Order("id ASC").Find(&list).Error
	return list, err
}

func (s *MySQLStore) ListEnabledEmailTemplates() ([]model.EmailTemplate, error) {
	var list []model.EmailTemplate
	err := s.db.Where("enabled = ?", true).Order("id ASC").Find(&list).Error
	return list, err
}

func (s *MySQLStore) CreateEmailSendRecord(item *model.EmailSendRecord) error {
	return s.db.Create(item).Error
}

func (s *MySQLStore) HasSuccessfulEmailSend(orderID, templateCode string) (bool, error) {
	if orderID == "" || templateCode == "" {
		return false, nil
	}
	var n int64
	err := s.db.Model(&model.EmailSendRecord{}).
		Where("order_id = ? AND template_code = ? AND status = ?", orderID, templateCode, model.EmailRecordSuccess).
		Count(&n).Error
	return n > 0, err
}

func (s *MySQLStore) HasSuccessfulOrderEmail(orderID string) (bool, error) {
	if orderID == "" {
		return false, nil
	}
	var n int64
	err := s.db.Model(&model.EmailSendRecord{}).
		Where("order_id = ? AND status = ? AND template_code <> ?", orderID, model.EmailRecordSuccess, "test").
		Count(&n).Error
	return n > 0, err
}

func (s *MySQLStore) ListEmailSendRecords(filter EmailSendRecordFilter) ([]model.EmailSendRecord, error) {
	q := s.db.Model(&model.EmailSendRecord{})
	if filter.Merchant != "" {
		q = q.Where("merchant LIKE ?", "%"+filter.Merchant+"%")
	}
	if filter.OrderNo != "" {
		like := "%" + filter.OrderNo + "%"
		q = q.Where("order_no LIKE ? OR order_id LIKE ?", like, like)
	}
	if filter.Email != "" {
		q = q.Where("to_email LIKE ?", "%"+filter.Email+"%")
	}
	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}
	var list []model.EmailSendRecord
	err := q.Order("id DESC").Limit(300).Find(&list).Error
	return list, err
}
