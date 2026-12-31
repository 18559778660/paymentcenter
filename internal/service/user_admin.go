package service

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"paymentcenter/internal/model"
	"paymentcenter/internal/store"
)

var (
	ErrUserNotFound         = errors.New("user not found")
	ErrUserUsernameExists   = errors.New("user username exists")
	ErrUserUsernameInvalid  = errors.New("user username invalid")
	ErrUserPasswordInvalid  = errors.New("user password invalid")
	ErrUserRoleInvalid      = errors.New("user role invalid")
	ErrUserSuperLocked      = errors.New("super user locked")
	ErrUserManageForbidden  = errors.New("user manage forbidden")
	ErrUserCannotDeleteSelf = errors.New("cannot delete current user")
)

var staffUsernamePattern = regexp.MustCompile(`^[a-zA-Z0-9-]+$`)

var staffRoleCodes = map[string]struct{}{
	"admin":            {},
	"operator":         {},
	"customer_service": {},
}

// StaffUserItem 用户管理列表行。
type StaffUserItem struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
	RealName string `json:"realName"`
	RoleCode string `json:"roleCode"`
	RoleName string `json:"roleName"`
	Status   int    `json:"status"`
	Locked   bool   `json:"locked"`
}

// StaffRoleOption 用户管理可选角色。
type StaffRoleOption struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// CreateStaffUserRequest 新增后台员工。
type CreateStaffUserRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
	RealName string `json:"realName"`
	RoleCode string `json:"roleCode" binding:"required"`
	Status   *int   `json:"status"`
}

// UpdateStaffUserRequest 更新后台员工资料和角色。
type UpdateStaffUserRequest struct {
	RealName string `json:"realName"`
	RoleCode string `json:"roleCode" binding:"required"`
	Status   *int   `json:"status"`
}

// ResetStaffUserPasswordRequest 重置后台员工密码。
type ResetStaffUserPasswordRequest struct {
	Password string `json:"password" binding:"required"`
}

func isStaffRole(code string) bool {
	_, ok := staffRoleCodes[code]
	return ok
}

func validStaffPassword(password string) bool {
	n := utf8.RuneCountInString(password)
	return n >= 6 && n <= 20
}

// ListStaffRoleOptions 返回用户管理可分配的角色，不含超管、商户和分配子账号。
func (a *App) ListStaffRoleOptions(operator AuthUser) ([]StaffRoleOption, error) {
	if !operatorHasAdminRole(operator) {
		return nil, ErrUserManageForbidden
	}
	roles, err := a.store.ListRoles()
	if err != nil {
		return nil, err
	}
	out := make([]StaffRoleOption, 0, len(staffRoleCodes))
	for _, role := range roles {
		if !isStaffRole(role.Code) || role.Status != model.RoleStatusEnabled {
			continue
		}
		out = append(out, StaffRoleOption{Code: role.Code, Name: role.Name})
	}
	return out, nil
}

// ListAdminUsers 后台员工列表。商户和分配子账号不在这里维护。
func (a *App) ListAdminUsers(operator AuthUser) ([]StaffUserItem, error) {
	if !operatorHasAdminRole(operator) {
		return nil, ErrUserManageForbidden
	}
	users, err := a.store.ListStaffUsers()
	if err != nil {
		return nil, err
	}
	out := make([]StaffUserItem, 0, len(users))
	for _, user := range users {
		item, err := a.toStaffUserItem(user)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

// CreateAdminUser 新增后台员工，并挂到管理员、运营或客服角色。
func (a *App) CreateAdminUser(req CreateStaffUserRequest, operator AuthUser) (*StaffUserItem, error) {
	if !operatorHasAdminRole(operator) {
		return nil, ErrUserManageForbidden
	}
	username := strings.TrimSpace(req.Username)
	if !staffUsernamePattern.MatchString(username) {
		return nil, ErrUserUsernameInvalid
	}
	if !validStaffPassword(req.Password) {
		return nil, ErrUserPasswordInvalid
	}
	role, err := a.loadStaffRole(req.RoleCode)
	if err != nil {
		return nil, err
	}
	if _, err := a.store.FindUserByUsername(username); err == nil {
		return nil, ErrUserUsernameExists
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	hash, err := a.hashPassword(req.Password)
	if err != nil {
		return nil, err
	}
	realName := strings.TrimSpace(req.RealName)
	if realName == "" {
		realName = username
	}
	status := model.UserStatusEnabled
	if req.Status != nil {
		status = *req.Status
	}
	user := &model.User{
		Username:     username,
		PasswordHash: hash,
		RealName:     realName,
		HomePath:     "/dashboard/analytics",
		Type:         model.UserTypeAdmin,
		Status:       status,
	}
	if err := a.store.CreateUser(user); err != nil {
		return nil, err
	}
	if err := a.store.ReplaceUserRole(user.ID, role.ID); err != nil {
		return nil, err
	}
	item, err := a.toStaffUserItem(*user)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// UpdateAdminUser 更新后台员工显示名、角色和状态。超管不能改。
func (a *App) UpdateAdminUser(id uint, req UpdateStaffUserRequest, operator AuthUser) (*StaffUserItem, error) {
	if !operatorHasAdminRole(operator) {
		return nil, ErrUserManageForbidden
	}
	user, err := a.loadStaffUser(id)
	if err != nil {
		return nil, err
	}
	locked, err := a.isLockedStaffUser(*user)
	if err != nil {
		return nil, err
	}
	if locked {
		return nil, ErrUserSuperLocked
	}
	role, err := a.loadStaffRole(req.RoleCode)
	if err != nil {
		return nil, err
	}
	realName := strings.TrimSpace(req.RealName)
	if realName == "" {
		realName = user.Username
	}
	user.RealName = realName
	if req.Status != nil {
		user.Status = *req.Status
	}
	if err := a.store.SaveUser(user); err != nil {
		return nil, err
	}
	if err := a.store.ReplaceUserRole(user.ID, role.ID); err != nil {
		return nil, err
	}
	item, err := a.toStaffUserItem(*user)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// ResetAdminUserPassword 重置后台员工密码。超管密码不在这里改。
func (a *App) ResetAdminUserPassword(id uint, req ResetStaffUserPasswordRequest, operator AuthUser) error {
	if !operatorHasAdminRole(operator) {
		return ErrUserManageForbidden
	}
	user, err := a.loadStaffUser(id)
	if err != nil {
		return err
	}
	locked, err := a.isLockedStaffUser(*user)
	if err != nil {
		return err
	}
	if locked {
		return ErrUserSuperLocked
	}
	if !validStaffPassword(req.Password) {
		return ErrUserPasswordInvalid
	}
	hash, err := a.hashPassword(req.Password)
	if err != nil {
		return err
	}
	user.PasswordHash = hash
	return a.store.SaveUser(user)
}

// DeleteAdminUser 删除后台员工。超管和当前登录账号不能删。
func (a *App) DeleteAdminUser(id uint, operator AuthUser) error {
	if !operatorHasAdminRole(operator) {
		return ErrUserManageForbidden
	}
	user, err := a.loadStaffUser(id)
	if err != nil {
		return err
	}
	locked, err := a.isLockedStaffUser(*user)
	if err != nil {
		return err
	}
	if locked {
		return ErrUserSuperLocked
	}
	if user.ID == operator.ID {
		return ErrUserCannotDeleteSelf
	}
	if err := a.store.DeleteUserRolesByUserID(user.ID); err != nil {
		return err
	}
	return a.store.DeleteUser(user.ID)
}

func (a *App) loadStaffUser(id uint) (*model.User, error) {
	user, err := a.store.GetUserByID(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	if user.Type != model.UserTypeAdmin {
		return nil, ErrUserNotFound
	}
	return user, nil
}

func (a *App) loadStaffRole(code string) (*model.Role, error) {
	code = strings.TrimSpace(code)
	if !isStaffRole(code) {
		return nil, ErrUserRoleInvalid
	}
	role, err := a.store.FindRoleByCode(code)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrUserRoleInvalid
		}
		return nil, err
	}
	if role.Status != model.RoleStatusEnabled {
		return nil, ErrUserRoleInvalid
	}
	return role, nil
}

func (a *App) isLockedStaffUser(user model.User) (bool, error) {
	roles, err := a.store.ListRolesByUserID(user.ID)
	if err != nil {
		return false, err
	}
	for _, role := range roles {
		if role.Code == "super" {
			return true, nil
		}
	}
	return false, nil
}

func (a *App) toStaffUserItem(user model.User) (StaffUserItem, error) {
	roles, err := a.store.ListRolesByUserID(user.ID)
	if err != nil {
		return StaffUserItem{}, err
	}
	item := StaffUserItem{
		ID:       user.ID,
		Username: user.Username,
		RealName: user.RealName,
		Status:   user.Status,
	}
	if item.RealName == "" {
		item.RealName = user.Username
	}
	if len(roles) > 0 {
		item.RoleCode = roles[0].Code
		item.RoleName = roles[0].Name
		item.Locked = roles[0].Code == "super"
	}
	return item, nil
}
