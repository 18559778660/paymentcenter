package controller

import (
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"paymentcenter/internal/model"
	"paymentcenter/internal/service"
	"paymentcenter/internal/util/response"
)

// LogisticsController 控制层：物流管理。
type LogisticsController struct {
	app *service.App
}

func NewLogisticsController(app *service.App) *LogisticsController {
	return &LogisticsController{app: app}
}

func (l *LogisticsController) List(c *gin.Context) {
	q := service.LogisticsOrderListQuery{
		OrderNo:     c.Query("orderNo"),
		TrackingNo:  c.Query("trackingNo"),
		Email:       c.Query("email"),
		Status:      c.Query("status"),
		CreatedFrom: c.Query("createdFrom"),
		CreatedTo:   c.Query("createdTo"),
		PaidFrom:    c.Query("paidFrom"),
		PaidTo:      c.Query("paidTo"),
	}
	if raw := c.Query("merchantId"); raw != "" {
		n, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			response.Fail(c, "无效的商户ID")
			return
		}
		q.MerchantID = uint(n)
	}
	if raw := c.Query("accountId"); raw != "" {
		n, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			response.Fail(c, "无效的账号ID")
			return
		}
		q.AccountID = uint(n)
	}
	list, err := l.app.ListLogisticsOrders(q)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Success(c, list)
}

func (l *LogisticsController) Import(c *gin.Context) {
	merchantID, err := strconv.ParseUint(strings.TrimSpace(c.PostForm("merchantId")), 10, 64)
	if err != nil || merchantID == 0 {
		response.Fail(c, "请选择商户")
		return
	}
	file, err := c.FormFile("file")
	if err != nil {
		response.Fail(c, "请上传单个文件")
		return
	}
	if file.Size > 10*1024*1024 {
		response.Fail(c, "文件不能超过 10MB")
		return
	}
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if ext != ".xlsx" && ext != ".csv" && ext != ".txt" {
		response.Fail(c, "仅支持 xlsx / csv / txt 文件")
		return
	}
	src, err := file.Open()
	if err != nil {
		response.Fail(c, "无法读取文件")
		return
	}
	defer src.Close()
	data, err := io.ReadAll(src)
	if err != nil {
		response.Fail(c, "无法读取文件")
		return
	}
	result, err := l.app.ImportLogisticsOrders(uint(merchantID), file.Filename, data, operatorName(c))
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.SuccessMsg(c, result, "imported")
}

type logisticsIDsRequest struct {
	IDs []uint `json:"ids"`
}

func (l *LogisticsController) Resubmit(c *gin.Context) {
	l.updateStatus(c, model.LogisticsStatusSuccess)
}

func (l *LogisticsController) Cancel(c *gin.Context) {
	l.updateStatus(c, model.LogisticsStatusCancelled)
}

func (l *LogisticsController) updateStatus(c *gin.Context, status string) {
	var req logisticsIDsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	n, err := l.app.UpdateLogisticsOrderStatus(req.IDs, status, operatorName(c))
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Success(c, gin.H{"updated": n})
}
