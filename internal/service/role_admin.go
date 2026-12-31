package service

import (
	"errors"
	"strings"

	"paymentcenter/internal/model"
	"paymentcenter/internal/store"
)

var (
	ErrRoleNotFound      = errors.New("role not found")
	ErrRoleCodeExists    = errors.New("role code exists")
	ErrRoleCodeInvalid   = errors.New("role code invalid")
	ErrRoleNameInvalid   = errors.New("role name invalid")
	ErrRoleBuiltinLocked = errors.New("builtin role locked")
	ErrRoleHasUsers      = errors.New("role has users")
	ErrRoleMenuInvalid   = errors.New("role menu invalid")
	ErrRoleSuperMenus    = errors.New("super role menus locked")
	ErrRoleFixedOnly     = errors.New("role not in fixed list")
)

// FixedRole 系统固定角色，编码和名称都不允许手写。
type FixedRole struct {
	Code   string
	Name   string
	Remark string
}

var fixedRoles = []FixedRole{
	{Code: "super", Name: "超级管理员", Remark: "拥有全部权限"},
	{Code: "admin", Name: "管理员", Remark: "日常运营权限"},
	{Code: "merchant", Name: "商户", Remark: "商户后台账号"},
	{Code: "distribution", Name: "分配子账号", Remark: "可登录并查看通道账号"},
	{Code: "operator", Name: "运营", Remark: "运营岗位"},
	{Code: "customer_service", Name: "客服", Remark: "客服岗位"},
}

var builtinRoleCodes = map[string]struct{}{}

func init() {
	for _, role := range fixedRoles {
		builtinRoleCodes[role.Code] = struct{}{}
	}
}

func findFixedRole(code string) (FixedRole, bool) {
	for _, role := range fixedRoles {
		if role.Code == code {
			return role, true
		}
	}
	return FixedRole{}, false
}

// RoleListItem 角色管理列表行。
type RoleListItem struct {
	ID        uint   `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Remark    string `json:"remark"`
	Status    int    `json:"status"`
	Builtin   bool   `json:"builtin"`
	MenuCount int64  `json:"menuCount"`
	UserCount int64  `json:"userCount"`
}

// RoleUserItem 角色下已绑定的登录账号。
type RoleUserItem struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
	RealName string `json:"realName"`
	Type     string `json:"type"`
	Status   int    `json:"status"`
}

// RoleDetail 角色详情：菜单分配和绑定账号。
type RoleDetail struct {
	RoleListItem
	MenuIDs []uint         `json:"menuIds"`
	Users   []RoleUserItem `json:"users"`
}

// SaveRoleRequest 创建/更新角色。
type SaveRoleRequest struct {
	Code   string `json:"code"`
	Name   string `json:"name" binding:"required"`
	Remark string `json:"remark"`
	Status *int   `json:"status"`
}

// SaveRoleMenusRequest 保存角色菜单。
type SaveRoleMenusRequest struct {
	MenuIDs []uint `json:"menuIds"`
}

func isBuiltinRole(code string) bool {
	_, ok := builtinRoleCodes[code]
	return ok
}

// ListAdminRoles 角色管理列表。
func (a *App) ListAdminRoles() ([]RoleListItem, error) {
	roles, err := a.store.ListRoles()
	if err != nil {
		return nil, err
	}
	out := make([]RoleListItem, 0, len(roles))
	for _, role := range roles {
		item, err := a.toRoleListItem(role)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

// GetAdminRole 角色详情，含菜单和绑定账号。
func (a *App) GetAdminRole(id uint) (*RoleDetail, error) {
	role, err := a.store.GetRoleByID(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrRoleNotFound
		}
		return nil, err
	}
	item, err := a.toRoleListItem(*role)
	if err != nil {
		return nil, err
	}
	menuIDs, err := a.store.ListMenuIDsByRoleID(role.ID)
	if err != nil {
		return nil, err
	}
	if role.Code == "super" {
		menus, err := a.store.ListAllMenus()
		if err != nil {
			return nil, err
		}
		menuIDs = make([]uint, 0, len(menus))
		for _, menu := range menus {
			menuIDs = append(menuIDs, menu.ID)
		}
	}
	users, err := a.store.ListUsersByRoleID(role.ID)
	if err != nil {
		return nil, err
	}
	userItems := make([]RoleUserItem, 0, len(users))
	for _, user := range users {
		userItems = append(userItems, RoleUserItem{
			ID:       user.ID,
			Username: user.Username,
			RealName: user.RealName,
			Type:     user.Type,
			Status:   user.Status,
		})
	}
	return &RoleDetail{
		RoleListItem: item,
		MenuIDs:      menuIDs,
		Users:        userItems,
	}, nil
}

// CreateAdminRole 只能补回固定角色，编码和名称以系统清单为准。
func (a *App) CreateAdminRole(req SaveRoleRequest) (*RoleListItem, error) {
	code := strings.TrimSpace(req.Code)
	fixed, ok := findFixedRole(code)
	if !ok {
		return nil, ErrRoleFixedOnly
	}
	if _, err := a.store.FindRoleByCode(code); err == nil {
		return nil, ErrRoleCodeExists
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	status := model.RoleStatusEnabled
	if req.Status != nil {
		status = *req.Status
	}
	remark := strings.TrimSpace(req.Remark)
	if remark == "" {
		remark = fixed.Remark
	}
	role := &model.Role{
		Code:   fixed.Code,
		Name:   fixed.Name,
		Remark: remark,
		Status: status,
	}
	if err := a.store.CreateRole(role); err != nil {
		return nil, err
	}
	item, err := a.toRoleListItem(*role)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// UpdateAdminRole 更新角色名称、备注和状态。内置角色编码不可改。
func (a *App) UpdateAdminRole(id uint, req SaveRoleRequest) (*RoleListItem, error) {
	role, err := a.store.GetRoleByID(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrRoleNotFound
		}
		return nil, err
	}
	if isBuiltinRole(role.Code) {
		if fixed, ok := findFixedRole(role.Code); ok {
			role.Name = fixed.Name
		}
	} else {
		name := strings.TrimSpace(req.Name)
		if name == "" {
			return nil, ErrRoleNameInvalid
		}
		role.Name = name
	}
	role.Remark = strings.TrimSpace(req.Remark)
	if req.Status != nil {
		role.Status = *req.Status
	}
	if err := a.store.SaveRole(role); err != nil {
		return nil, err
	}
	item, err := a.toRoleListItem(*role)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// DeleteAdminRole 删除自定义角色。内置角色和仍有账号的角色不能删。
func (a *App) DeleteAdminRole(id uint) error {
	role, err := a.store.GetRoleByID(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrRoleNotFound
		}
		return err
	}
	if isBuiltinRole(role.Code) {
		return ErrRoleBuiltinLocked
	}
	count, err := a.store.CountUsersByRoleID(role.ID)
	if err != nil {
		return err
	}
	if count > 0 {
		return ErrRoleHasUsers
	}
	if err := a.store.DeleteRoleMenusByRoleID(role.ID); err != nil {
		return err
	}
	if err := a.store.DeleteUserRolesByRoleID(role.ID); err != nil {
		return err
	}
	return a.store.DeleteRole(role.ID)
}

// SaveAdminRoleMenus 保存角色菜单。勾选子菜单时自动补上上级目录。
func (a *App) SaveAdminRoleMenus(id uint, req SaveRoleMenusRequest) (*RoleDetail, error) {
	role, err := a.store.GetRoleByID(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrRoleNotFound
		}
		return nil, err
	}
	if role.Code == "super" {
		return nil, ErrRoleSuperMenus
	}
	menus, err := a.store.ListAllMenus()
	if err != nil {
		return nil, err
	}
	byID := map[uint]model.Menu{}
	for _, menu := range menus {
		byID[menu.ID] = menu
	}
	selected := map[uint]struct{}{}
	for _, menuID := range req.MenuIDs {
		menu, ok := byID[menuID]
		if !ok {
			return nil, ErrRoleMenuInvalid
		}
		selected[menu.ID] = struct{}{}
		parentID := menu.ParentID
		for parentID > 0 {
			parent, ok := byID[parentID]
			if !ok {
				break
			}
			selected[parent.ID] = struct{}{}
			parentID = parent.ParentID
		}
	}
	menuIDs := make([]uint, 0, len(selected))
	for menuID := range selected {
		menuIDs = append(menuIDs, menuID)
	}
	if err := a.store.ReplaceRoleMenus(role.ID, menuIDs); err != nil {
		return nil, err
	}
	return a.GetAdminRole(role.ID)
}

func (a *App) toRoleListItem(role model.Role) (RoleListItem, error) {
	menuCount, err := a.store.CountMenusByRoleID(role.ID)
	if err != nil {
		return RoleListItem{}, err
	}
	if role.Code == "super" {
		menus, err := a.store.ListAllMenus()
		if err != nil {
			return RoleListItem{}, err
		}
		menuCount = int64(len(menus))
	}
	userCount, err := a.store.CountUsersByRoleID(role.ID)
	if err != nil {
		return RoleListItem{}, err
	}
	return RoleListItem{
		ID:        role.ID,
		Code:      role.Code,
		Name:      role.Name,
		Remark:    role.Remark,
		Status:    role.Status,
		Builtin:   isBuiltinRole(role.Code),
		MenuCount: menuCount,
		UserCount: userCount,
	}, nil
}
