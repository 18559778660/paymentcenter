package http

import (
	"os"

	"github.com/gin-gonic/gin"

	"paymentcenter/internal/config"
	"paymentcenter/internal/controller"
	"paymentcenter/internal/middleware"
	"paymentcenter/internal/service"
)

type Router struct {
	engine *gin.Engine
}

func NewRouter(cfg config.Config, app *service.App) *Router {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.RemoveExtraSlash = true
	r.Use(gin.Logger(), gin.Recovery(), middleware.CORS())
	_ = os.MkdirAll("./uploads", 0o755)
	r.Static("/api/files", "./uploads")

	healthController := controller.NewHealthController(cfg)
	authController := controller.NewAuthController(app)
	menuController := controller.NewMenuController(app)
	roleController := controller.NewRoleController(app)
	userController := controller.NewUserController(app)
	merchantController := controller.NewMerchantController(app)
	merchantGroupController := controller.NewMerchantGroupController(app)
	cardTypeController := controller.NewCardTypeController(app)
	currencyController := controller.NewCurrencyController(app)
	countryController := controller.NewCountryController(app)
	channelController := controller.NewChannelController(app)
	siteAController := controller.NewSiteAController(app)
	siteBController := controller.NewSiteBController(app)
	channelAccountController := controller.NewChannelAccountController(app)
	channelGroupController := controller.NewChannelGroupController(app)
	assignUserController := controller.NewAssignUserController(app)
	stripeWordBankController := controller.NewStripeWordBankController(app)
	gatewayController := controller.NewGatewayController(app)
	orderController := controller.NewOrderController(app)
	orderLogController := controller.NewOrderLogController(app)
	systemLogController := controller.NewSystemLogController(app)
	dashboardController := controller.NewDashboardController(app)
	logisticsController := controller.NewLogisticsController(app)
	emailController := controller.NewEmailController(app)

	api := r.Group("/api")
	{
		// A 站对接网关，无需登录
		api.GET("/gateway", gatewayController.Access)
		api.POST("/gateway/pay", gatewayController.Pay)
		api.POST("/gateway/orderStatusUpdate", gatewayController.OrderStatusUpdate)
		api.POST("/gateway/getInfo", gatewayController.GetInfo)
		api.GET("/gateway/getInfo", gatewayController.GetInfo)
		// 路1遗留：Stripe 直连支付中心时的回调入口。路2 已改为 Stripe→B站/hook→orderStatusUpdate，当前付款链路不用这条。
		api.POST("/webhooks/stripe", gatewayController.StripeWebhook)

		api.POST("/auth/login", authController.Login)
		// 退出不校验 token：前端可能已清本地 token，或 token 已过期，仍应能成功退出
		api.POST("/auth/logout", authController.Logout)

		authed := api.Group("")
		authed.Use(middleware.Auth(app))
		{
			// 用户信息
			authed.GET("/user/info", authController.UserInfo)
			// 用户权限码
			authed.GET("/auth/codes", authController.Codes)
			// 用户菜单
			authed.GET("/menu/all", authController.Menus)

			// 菜单管理
			authed.GET("/system/menu/list", menuController.List)
			authed.GET("/system/menu/name-exists", menuController.NameExists)
			authed.GET("/system/menu/path-exists", menuController.PathExists)
			authed.POST("/system/menu", menuController.Create)
			authed.PUT("/system/menu/:id", menuController.Update)
			authed.DELETE("/system/menu/:id", menuController.Delete)

			// 角色管理
			authed.GET("/system/role/list", roleController.List)
			authed.GET("/system/role/:id", roleController.Detail)
			authed.POST("/system/role", roleController.Create)
			authed.PUT("/system/role/:id", roleController.Update)
			authed.PUT("/system/role/:id/menus", roleController.SaveMenus)
			authed.DELETE("/system/role/:id", roleController.Delete)

			// 用户管理：只维护后台员工，超管锁定。
			authed.GET("/system/user/list", userController.List)
			authed.GET("/system/user/role-options", userController.RoleOptions)
			authed.POST("/system/user", userController.Create)
			authed.PUT("/system/user/:id", userController.Update)
			authed.PUT("/system/user/:id/password", userController.ResetPassword)
			authed.DELETE("/system/user/:id", userController.Delete)

			// 商户管理
			authed.GET("/merchants", merchantController.List)
			authed.GET("/merchants/options", merchantController.Options)
			authed.POST("/merchants", merchantController.Create)
			authed.PUT("/merchants/:id", merchantController.Update)
			authed.PUT("/merchants/:id/star", merchantController.SetStar)
			authed.PUT("/merchants/:id/status", merchantController.SetStatus)
			authed.POST("/upload/avatar", merchantController.UploadAvatar)

			// 商户分组
			authed.GET("/merchant-groups", merchantGroupController.List)
			authed.POST("/merchant-groups", merchantGroupController.Create)
			authed.PUT("/merchant-groups/:id", merchantGroupController.Update)
			authed.DELETE("/merchant-groups/:id", merchantGroupController.Delete)

			// 卡头验证
			authed.GET("/card-types", cardTypeController.List)
			authed.GET("/card-types/brands", cardTypeController.Brands)
			authed.POST("/card-types", cardTypeController.Create)
			authed.PUT("/card-types/:id", cardTypeController.Update)

			// 货币列表
			authed.GET("/currencies", currencyController.List)
			authed.GET("/currencies/options", currencyController.Options)
			authed.POST("/currencies/refresh-rates", currencyController.RefreshRates)
			authed.POST("/currencies", currencyController.Create)
			authed.PUT("/currencies/:id", currencyController.Update)
			authed.DELETE("/currencies/:id", currencyController.Delete)

			// 国家列表
			authed.GET("/countries", countryController.List)
			authed.GET("/countries/options", countryController.Options)
			authed.POST("/countries", countryController.Create)
			authed.PUT("/countries/:id", countryController.Update)
			authed.DELETE("/countries/:id", countryController.Delete)

			// 通道列表
			authed.GET("/channels", channelController.List)
			authed.GET("/channels/platforms", channelController.Platforms)
			authed.POST("/channels", channelController.Create)
			authed.PUT("/channels/:id", channelController.Update)
			authed.PUT("/channels/:id/limits", channelController.UpdateLimits)
			authed.PUT("/channels/:id/status", channelController.SetStatus)
			authed.DELETE("/channels/:id", channelController.Delete)
			authed.POST("/channels/:id/package", channelController.UploadPackage)
			authed.GET("/channels/:id/package", channelController.DownloadPackage)

			// 通道账号
			authed.GET("/channel-accounts", channelAccountController.List)
			authed.POST("/channel-accounts", channelAccountController.Create)
			authed.POST("/channel-accounts/clear-closed", channelAccountController.ClearClosed)
			authed.PUT("/channel-accounts/:id", channelAccountController.Update)
			authed.PUT("/channel-accounts/:id/limits", channelAccountController.UpdateLimits)
			authed.PUT("/channel-accounts/:id/status", channelAccountController.SetStatus)
			authed.DELETE("/channel-accounts/:id", channelAccountController.Delete)

			// 通道分组
			authed.GET("/channel-groups", channelGroupController.List)
			authed.POST("/channel-groups", channelGroupController.Create)
			authed.PUT("/channel-groups/:id", channelGroupController.Update)
			authed.DELETE("/channel-groups/:id", channelGroupController.Delete)
			authed.GET("/channel-groups/:id/accounts", channelGroupController.ListAccounts)
			authed.PUT("/channel-groups/:id/accounts/:accountId/membership", channelGroupController.SetAccountMembership)

			// 账号分配
			authed.GET("/assign-users", assignUserController.List)
			authed.POST("/assign-users", assignUserController.Create)
			authed.PUT("/assign-users/:id/password", assignUserController.ResetPassword)
			authed.GET("/assign-users/:id/accounts", assignUserController.ListAccounts)
			authed.PUT("/assign-users/:id/accounts/:accountId/assignment", assignUserController.SetAccountAssignment)

			// A 站管理
			authed.GET("/site-as", siteAController.List)
			authed.POST("/site-as", siteAController.Create)
			authed.PUT("/site-as/batch-status", siteAController.BatchStatus)

			// B 站管理
			authed.GET("/site-bs", siteBController.List)
			authed.GET("/site-bs/:id/gateways", siteBController.Gateways)
			authed.POST("/site-bs/update-code", siteBController.UpdateCode)
			authed.POST("/site-bs", siteBController.Create)
			authed.PUT("/site-bs/:id", siteBController.Update)
			authed.PUT("/site-bs/:id/status", siteBController.SetStatus)

			// Stripe 单词库
			authed.GET("/stripe-word-banks", stripeWordBankController.List)
			authed.POST("/stripe-word-banks", stripeWordBankController.Create)
			authed.PUT("/stripe-word-banks/:id", stripeWordBankController.Update)
			authed.DELETE("/stripe-word-banks/:id", stripeWordBankController.Delete)

			// 健康检查
			authed.GET("/health", healthController.Health)

			authed.GET("/dashboard/overview", dashboardController.Overview)

			// 订单管理（查询 / 汇总 / 人工补单）；summary 须在 :id 之前注册
			authed.GET("/orders", orderController.List)
			authed.GET("/orders/summary", orderController.Summary)
			authed.GET("/orders/:id", orderController.Get)
			authed.POST("/orders/:id/paid", orderController.MarkPaid)
			authed.POST("/orders/:id/failed", orderController.MarkFailed)
			authed.POST("/orders/:id/refund", orderController.Refund)
			authed.POST("/orders/:id/sync-fee", orderController.SyncFee)

			// 订单日志
			authed.GET("/order-logs", orderLogController.List)
			authed.GET("/system-logs", systemLogController.List)

			// 物流管理
			authed.GET("/logistics-orders", logisticsController.List)
			authed.POST("/logistics-orders/import", logisticsController.Import)
			authed.POST("/logistics-orders/resubmit", logisticsController.Resubmit)
			authed.POST("/logistics-orders/cancel", logisticsController.Cancel)

			// 邮件管理
			authed.GET("/email/servers", emailController.ListServers)
			authed.POST("/email/servers", emailController.CreateServer)
			authed.PUT("/email/servers/:id", emailController.UpdateServer)
			authed.PUT("/email/servers/:id/status", emailController.SetServerEnabled)
			authed.DELETE("/email/servers/:id", emailController.DeleteServer)
			authed.POST("/email/servers/:id/test", emailController.TestServer)
			authed.GET("/email/templates", emailController.ListTemplates)
			authed.POST("/email/templates", emailController.CreateTemplate)
			authed.PUT("/email/templates/:id", emailController.UpdateTemplate)
			authed.PUT("/email/templates/:id/status", emailController.SetTemplateEnabled)
			authed.DELETE("/email/templates/:id", emailController.DeleteTemplate)
			authed.GET("/email/records", emailController.ListRecords)
		}
	}

	return &Router{engine: r}
}

func (r *Router) Run(addr string) error {
	return r.engine.Run(addr)
}
