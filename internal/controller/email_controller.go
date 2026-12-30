package controller

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"

	"paymentcenter/internal/service"
	"paymentcenter/internal/util/response"
)

type EmailController struct {
	app *service.App
}

func NewEmailController(app *service.App) *EmailController {
	return &EmailController{app: app}
}

func (e *EmailController) ListServers(c *gin.Context) {
	list, err := e.app.ListEmailServers()
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Success(c, list)
}

func (e *EmailController) CreateServer(c *gin.Context) {
	var req service.EmailServerSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	item, err := e.app.CreateEmailServer(req)
	if err != nil {
		writeEmailError(c, err)
		return
	}
	response.SuccessMsg(c, item, "created")
}

func (e *EmailController) UpdateServer(c *gin.Context) {
	id, err := parseEmailID(c)
	if err != nil {
		response.Fail(c, "无效的服务器ID")
		return
	}
	var req service.EmailServerSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	item, err := e.app.UpdateEmailServer(id, req)
	if err != nil {
		writeEmailError(c, err)
		return
	}
	response.SuccessMsg(c, item, "updated")
}

func (e *EmailController) SetServerEnabled(c *gin.Context) {
	id, err := parseEmailID(c)
	if err != nil {
		response.Fail(c, "无效的服务器ID")
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	item, err := e.app.SetEmailServerEnabled(id, req.Enabled)
	if err != nil {
		writeEmailError(c, err)
		return
	}
	response.SuccessMsg(c, item, "updated")
}

func (e *EmailController) DeleteServer(c *gin.Context) {
	id, err := parseEmailID(c)
	if err != nil {
		response.Fail(c, "无效的服务器ID")
		return
	}
	if err := e.app.DeleteEmailServer(id); err != nil {
		writeEmailError(c, err)
		return
	}
	response.SuccessMsg(c, nil, "deleted")
}

func (e *EmailController) TestServer(c *gin.Context) {
	id, err := parseEmailID(c)
	if err != nil {
		response.Fail(c, "无效的服务器ID")
		return
	}
	var req struct {
		To string `json:"to"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	if err := e.app.SendEmailServerTest(id, req.To); err != nil {
		writeEmailError(c, err)
		return
	}
	response.SuccessMsg(c, nil, "sent")
}

func (e *EmailController) CreateTemplate(c *gin.Context) {
	var req service.EmailTemplateSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	item, err := e.app.CreateEmailTemplate(req)
	if err != nil {
		writeEmailError(c, err)
		return
	}
	response.SuccessMsg(c, item, "created")
}

func (e *EmailController) ListTemplates(c *gin.Context) {
	list, err := e.app.ListEmailTemplates()
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Success(c, list)
}

func (e *EmailController) UpdateTemplate(c *gin.Context) {
	id, err := parseEmailID(c)
	if err != nil {
		response.Fail(c, "无效的模板ID")
		return
	}
	var req service.EmailTemplateSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	item, err := e.app.UpdateEmailTemplate(id, req)
	if err != nil {
		writeEmailError(c, err)
		return
	}
	response.SuccessMsg(c, item, "updated")
}

func (e *EmailController) DeleteTemplate(c *gin.Context) {
	id, err := parseEmailID(c)
	if err != nil {
		response.Fail(c, "无效的模板ID")
		return
	}
	if err := e.app.DeleteEmailTemplate(id); err != nil {
		writeEmailError(c, err)
		return
	}
	response.SuccessMsg(c, nil, "deleted")
}

func (e *EmailController) SetTemplateEnabled(c *gin.Context) {
	id, err := parseEmailID(c)
	if err != nil {
		response.Fail(c, "无效的模板ID")
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	item, err := e.app.SetEmailTemplateEnabled(id, req.Enabled)
	if err != nil {
		writeEmailError(c, err)
		return
	}
	response.SuccessMsg(c, item, "updated")
}

func (e *EmailController) ListRecords(c *gin.Context) {
	list, err := e.app.ListEmailSendRecords(service.EmailSendRecordQuery{
		Merchant: c.Query("merchant"),
		OrderNo:  c.Query("orderNo"),
		Email:    c.Query("email"),
		Status:   c.Query("status"),
	})
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Success(c, list)
}

func parseEmailID(c *gin.Context) (uint, error) {
	n, err := strconv.ParseUint(c.Param("id"), 10, 64)
	return uint(n), err
}

func writeEmailError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrEmailServerNotFound):
		response.Fail(c, "发信服务器不存在")
	case errors.Is(err, service.ErrEmailTemplateNotFound):
		response.Fail(c, "邮件模板不存在")
	case errors.Is(err, service.ErrEmailInvalid):
		response.Fail(c, err.Error())
	default:
		response.Fail(c, err.Error())
	}
}
