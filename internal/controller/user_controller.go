package controller

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"

	"paymentcenter/internal/middleware"
	"paymentcenter/internal/service"
	"paymentcenter/internal/util/response"
)

// UserController 控制层：后台员工用户管理。
type UserController struct {
	app *service.App
}

// NewUserController 创建用户管理控制器。
func NewUserController(app *service.App) *UserController {
	return &UserController{app: app}
}

// List 返回后台员工列表。
func (u *UserController) List(c *gin.Context) {
	operator, ok := middleware.CurrentUser(c)
	if !ok {
		response.Fail(c, "未登录")
		return
	}
	list, err := u.app.ListAdminUsers(operator)
	if err != nil {
		u.writeError(c, err)
		return
	}
	response.Success(c, list)
}

// RoleOptions 返回可分配给员工的角色。
func (u *UserController) RoleOptions(c *gin.Context) {
	operator, ok := middleware.CurrentUser(c)
	if !ok {
		response.Fail(c, "未登录")
		return
	}
	list, err := u.app.ListStaffRoleOptions(operator)
	if err != nil {
		u.writeError(c, err)
		return
	}
	response.Success(c, list)
}

// Create 新增后台员工。
func (u *UserController) Create(c *gin.Context) {
	operator, ok := middleware.CurrentUser(c)
	if !ok {
		response.Fail(c, "未登录")
		return
	}
	var req service.CreateStaffUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	item, err := u.app.CreateAdminUser(req, operator)
	if err != nil {
		u.writeError(c, err)
		return
	}
	response.SuccessMsg(c, item, "created")
}

// Update 更新后台员工。
func (u *UserController) Update(c *gin.Context) {
	operator, ok := middleware.CurrentUser(c)
	if !ok {
		response.Fail(c, "未登录")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Fail(c, "无效的用户ID")
		return
	}
	var req service.UpdateStaffUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	item, err := u.app.UpdateAdminUser(uint(id), req, operator)
	if err != nil {
		u.writeError(c, err)
		return
	}
	response.SuccessMsg(c, item, "updated")
}

// ResetPassword 重置后台员工密码。
func (u *UserController) ResetPassword(c *gin.Context) {
	operator, ok := middleware.CurrentUser(c)
	if !ok {
		response.Fail(c, "未登录")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Fail(c, "无效的用户ID")
		return
	}
	var req service.ResetStaffUserPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	if err := u.app.ResetAdminUserPassword(uint(id), req, operator); err != nil {
		u.writeError(c, err)
		return
	}
	response.SuccessMsg(c, nil, "updated")
}

// Delete 删除后台员工。
func (u *UserController) Delete(c *gin.Context) {
	operator, ok := middleware.CurrentUser(c)
	if !ok {
		response.Fail(c, "未登录")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Fail(c, "无效的用户ID")
		return
	}
	if err := u.app.DeleteAdminUser(uint(id), operator); err != nil {
		u.writeError(c, err)
		return
	}
	response.SuccessMsg(c, nil, "deleted")
}

func (u *UserController) writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrUserManageForbidden):
		response.Fail(c, "没有用户管理权限")
	case errors.Is(err, service.ErrUserNotFound):
		response.Fail(c, "用户不存在")
	case errors.Is(err, service.ErrUserUsernameExists):
		response.Fail(c, "登录账号已存在")
	case errors.Is(err, service.ErrUserUsernameInvalid):
		response.Fail(c, "登录账号只能用字母、数字和中划线")
	case errors.Is(err, service.ErrUserPasswordInvalid):
		response.Fail(c, "密码长度需为 6 到 20 位")
	case errors.Is(err, service.ErrUserRoleInvalid):
		response.Fail(c, "请选择管理员、运营或客服角色")
	case errors.Is(err, service.ErrUserSuperLocked):
		response.Fail(c, "超级管理员不能修改")
	case errors.Is(err, service.ErrUserCannotDeleteSelf):
		response.Fail(c, "不能删除当前登录账号")
	default:
		response.Fail(c, err.Error())
	}
}
