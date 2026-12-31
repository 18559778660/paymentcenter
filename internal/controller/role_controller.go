package controller

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"

	"paymentcenter/internal/service"
	"paymentcenter/internal/util/response"
)

// RoleController 控制层：角色管理和菜单分配。
type RoleController struct {
	app *service.App
}

// NewRoleController 创建角色管理控制器。
func NewRoleController(app *service.App) *RoleController {
	return &RoleController{app: app}
}

// List 返回全部角色。
func (r *RoleController) List(c *gin.Context) {
	roles, err := r.app.ListAdminRoles()
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.Success(c, roles)
}

// Detail 返回角色菜单和绑定账号。
func (r *RoleController) Detail(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Fail(c, "无效的角色ID")
		return
	}
	role, err := r.app.GetAdminRole(uint(id))
	if err != nil {
		r.writeError(c, err)
		return
	}
	response.Success(c, role)
}

// Create 新增自定义角色。
func (r *RoleController) Create(c *gin.Context) {
	var req service.SaveRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	role, err := r.app.CreateAdminRole(req)
	if err != nil {
		r.writeError(c, err)
		return
	}
	response.SuccessMsg(c, role, "created")
}

// Update 更新角色资料。
func (r *RoleController) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Fail(c, "无效的角色ID")
		return
	}
	var req service.SaveRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	role, err := r.app.UpdateAdminRole(uint(id), req)
	if err != nil {
		r.writeError(c, err)
		return
	}
	response.SuccessMsg(c, role, "updated")
}

// SaveMenus 保存角色菜单分配。
func (r *RoleController) SaveMenus(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Fail(c, "无效的角色ID")
		return
	}
	var req service.SaveRoleMenusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	role, err := r.app.SaveAdminRoleMenus(uint(id), req)
	if err != nil {
		r.writeError(c, err)
		return
	}
	response.SuccessMsg(c, role, "updated")
}

// Delete 删除自定义角色。
func (r *RoleController) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Fail(c, "无效的角色ID")
		return
	}
	if err := r.app.DeleteAdminRole(uint(id)); err != nil {
		r.writeError(c, err)
		return
	}
	response.SuccessMsg(c, nil, "deleted")
}

func (r *RoleController) writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrRoleNotFound):
		response.Fail(c, "角色不存在")
	case errors.Is(err, service.ErrRoleCodeExists):
		response.Fail(c, "角色编码已存在")
	case errors.Is(err, service.ErrRoleCodeInvalid), errors.Is(err, service.ErrRoleFixedOnly):
		response.Fail(c, "只能选择系统固定角色")
	case errors.Is(err, service.ErrRoleNameInvalid):
		response.Fail(c, "请填写角色名称")
	case errors.Is(err, service.ErrRoleBuiltinLocked):
		response.Fail(c, "内置角色不能删除")
	case errors.Is(err, service.ErrRoleHasUsers):
		response.Fail(c, "该角色下还有账号，不能删除")
	case errors.Is(err, service.ErrRoleMenuInvalid):
		response.Fail(c, "菜单不存在")
	case errors.Is(err, service.ErrRoleSuperMenus):
		response.Fail(c, "超级管理员默认拥有全部菜单")
	default:
		response.Fail(c, err.Error())
	}
}
