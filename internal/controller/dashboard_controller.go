package controller

import (
	"github.com/gin-gonic/gin"

	"paymentcenter/internal/service"
	"paymentcenter/internal/util/response"
)

// DashboardController 控制层：首页统计。
type DashboardController struct {
	app *service.App
}

// NewDashboardController 创建首页统计控制器。
func NewDashboardController(app *service.App) *DashboardController {
	return &DashboardController{app: app}
}

// Overview 首页成功订单统计。
func (d *DashboardController) Overview(c *gin.Context) {
	data, err := d.app.GetHomeOverview()
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Success(c, data)
}
