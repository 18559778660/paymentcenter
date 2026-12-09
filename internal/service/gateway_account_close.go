package service

import (
	"strings"
	"time"

	"paymentcenter/internal/model"
)

const (
	unpaidPendingTimeout    = 20 * time.Minute
	unpaidPendingCloseCount = 3
)

func (a *App) closeChannelAccountIfUnpaidTimeout(accountID uint) bool {
	if accountID == 0 {
		return false
	}
	n, err := a.store.CountPendingOrdersByAccount(accountID, time.Now().UTC().Add(-unpaidPendingTimeout))
	if err != nil || n < unpaidPendingCloseCount {
		return false
	}
	return a.closeChannelAccountForReason(accountID, "unpaid", "system")
}

func (a *App) closeChannelAccountIfSiteBUnreachable(accountID uint, err error) {
	if accountID == 0 || !isSiteBUnreachable(err) {
		return
	}
	a.closeChannelAccountForReason(accountID, "closed8", "system")
}

func (a *App) closeChannelAccountForReason(accountID uint, reason, operator string) bool {
	item, err := a.store.GetChannelAccountByID(accountID)
	if err != nil || item == nil {
		return false
	}
	switch reason {
	case "unpaid":
		item.UnpaidClosed = true
	case "restricted":
		item.RestrictedClosed = true
	case "closed8":
		item.CannotOpenAt8 = true
	default:
		return false
	}
	item.Status = model.ChannelAccountStatusDisabled
	item.UpdatedBy = operator
	if err := a.store.SaveChannelAccount(item); err != nil {
		return false
	}
	return true
}

func isSiteBUnreachable(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	if strings.Contains(msg, "请求 B 站接单失败") || strings.Contains(msg, "请求 B 站 check.php 失败") {
		return true
	}
	if strings.Contains(msg, "读取 B 站响应失败") {
		return true
	}
	if strings.Contains(msg, "B 站接单 HTTP 502") ||
		strings.Contains(msg, "B 站接单 HTTP 503") ||
		strings.Contains(msg, "B 站接单 HTTP 504") ||
		strings.Contains(msg, "B 站 check.php HTTP 502") ||
		strings.Contains(msg, "B 站 check.php HTTP 503") ||
		strings.Contains(msg, "B 站 check.php HTTP 504") {
		return true
	}
	return false
}

func channelAccountClosedForRouting(item model.ChannelAccount) bool {
	return item.UnpaidClosed || item.RestrictedClosed || item.CannotOpenAt8
}
