package controller

import (
	"github.com/gin-gonic/gin"

	"paymentcenter/internal/service"
	"paymentcenter/internal/util/response"
)

// SystemLogController 控制层：系统请求日志。
type SystemLogController struct {
	app *service.App
}

func NewSystemLogController(app *service.App) *SystemLogController {
	return &SystemLogController{app: app}
}

func (m *SystemLogController) List(c *gin.Context) {
	q := service.SystemLogListQuery{
		Domain:      c.Query("domain"),
		Kind:        c.Query("kind"),
		Action:      c.Query("action"),
		CreatedFrom: c.Query("createdFrom"),
		CreatedTo:   c.Query("createdTo"),
	}
	if raw := c.Query("ok"); raw == "1" || raw == "true" {
		ok := true
		q.OK = &ok
	} else if raw == "0" || raw == "false" {
		ok := false
		q.OK = &ok
	}
	list, err := m.app.ListSystemLogs(q)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Success(c, list)
}
