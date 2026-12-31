package service

import (
	"strings"
	"time"

	"paymentcenter/internal/model"
	"paymentcenter/internal/store"
)

// Store 数据访问接口。service 只依赖这个抽象，不直接碰数据库。
type Store interface {
	SaveOrder(order *model.Order) error
	SavePaidOrderWithHold(order *model.Order) (int64, error)
	GetOrder(id string) (*model.Order, error)
	ListOrders(filter store.OrderListFilter) ([]*model.Order, error)
	CountPendingOrdersByAccount(accountID uint, olderThan time.Time) (int64, error)
	CountOrdersByStatus() ([]store.OrderStatusCount, error)
	SumPaidOrderAmountsByCurrency() ([]store.OrderPaidAmountByCurrency, error)
	ListPaidOrdersForHome() ([]store.PaidOrderHomeRow, error)
	ListOrdersInDailyWindow(filter store.DailyOrderWindowFilter) ([]model.Order, error)
	CountOrdersInDailyWindow(filter store.DailyOrderWindowFilter) (int64, error)
	CreateOrderLog(item *model.OrderLog) error
	ListOrderLogs(filter store.OrderLogListFilter) ([]model.OrderLog, error)
	CreateUser(user *model.User) error
	SaveUser(user *model.User) error
	GetUserByID(id uint) (*model.User, error)
	GetUsersByIDs(ids []uint) ([]model.User, error)
	FindUserByUsername(username string) (*model.User, error)
	ListStaffUsers() ([]model.User, error)
	DeleteUser(id uint) error
	DeleteUserRolesByUserID(userID uint) error
	ReplaceUserRole(userID, roleID uint) error
	CreateRole(role *model.Role) error
	FindRoleByCode(code string) (*model.Role, error)
	ListRolesByUserID(userID uint) ([]model.Role, error)
	EnsureUserRole(userID, roleID uint) error
	CreateMenu(menu *model.Menu) error
	FindMenuByName(name string) (*model.Menu, error)
	FindMenuByPath(path string) (*model.Menu, error)
	GetMenuByID(id uint) (*model.Menu, error)
	ListMenus() ([]model.Menu, error)
	ListAllMenus() ([]model.Menu, error)
	SaveMenu(menu *model.Menu) error
	DeleteMenu(id uint) error
	CountMenusByParentID(parentID uint) (int64, error)
	DeleteRoleMenusByMenuID(menuID uint) error
	MenuNameExists(name string, excludeID uint) (bool, error)
	MenuPathExists(path string, excludeID uint) (bool, error)
	EnsureRoleMenu(roleID, menuID uint) error
	ListMenusByUserID(userID uint) ([]model.Menu, error)
	ListRoles() ([]model.Role, error)
	GetRoleByID(id uint) (*model.Role, error)
	SaveRole(role *model.Role) error
	DeleteRole(id uint) error
	ListMenuIDsByRoleID(roleID uint) ([]uint, error)
	ReplaceRoleMenus(roleID uint, menuIDs []uint) error
	ListUsersByRoleID(roleID uint) ([]model.User, error)
	CountMenusByRoleID(roleID uint) (int64, error)
	DeleteOrphanRoleMenus() error
	CountUsersByRoleID(roleID uint) (int64, error)
	DeleteRoleMenusByRoleID(roleID uint) error
	DeleteUserRolesByRoleID(roleID uint) error
	CreateMerchant(m *model.Merchant) error
	SaveMerchant(m *model.Merchant) error
	GetMerchantByID(id uint) (*model.Merchant, error)
	FindMerchantByName(name string) (*model.Merchant, error)
	FindMerchantByAccount(account string) (*model.Merchant, error)
	FindMerchantBySecretKey(secretKey string) (*model.Merchant, error)
	MaxWINMerchantAccountSeq() (int, error)
	ListMerchants(filter store.MerchantListFilter) ([]model.Merchant, error)
	ListMerchantOptions() ([]model.Merchant, error)
	GetMerchantsByIDs(ids []uint) ([]model.Merchant, error)
	CreateMerchantGroup(g *model.MerchantGroup) error
	SaveMerchantGroup(g *model.MerchantGroup) error
	GetMerchantGroupByID(id uint) (*model.MerchantGroup, error)
	FindMerchantGroupByName(name string) (*model.MerchantGroup, error)
	ListMerchantGroups(filter store.MerchantGroupListFilter) ([]model.MerchantGroup, error)
	DeleteMerchantGroup(id uint) error
	ListMerchantGroupMembers(groupIDs []uint) ([]model.MerchantGroupMember, error)
	ReplaceMerchantGroupMembers(groupID uint, merchantIDs []uint) error
	CreateCardType(item *model.CardType) error
	SaveCardType(item *model.CardType) error
	GetCardTypeByID(id uint) (*model.CardType, error)
	FindCardTypeByCode(code string) (*model.CardType, error)
	ListCardTypes(filter store.CardTypeListFilter) ([]model.CardType, error)
	CountCardTypes() (int64, error)
	CreateCurrency(item *model.Currency) error
	SaveCurrency(item *model.Currency) error
	GetCurrencyByID(id uint) (*model.Currency, error)
	FindCurrencyByCode(code string) (*model.Currency, error)
	ListCurrencies(filter store.CurrencyListFilter) ([]model.Currency, error)
	CountCurrencies() (int64, error)
	DeleteCurrency(id uint) error
	CreateCountry(item *model.Country) error
	SaveCountry(item *model.Country) error
	GetCountryByID(id uint) (*model.Country, error)
	FindCountryByCode(code string) (*model.Country, error)
	ListCountries(filter store.CountryListFilter) ([]model.Country, error)
	CountCountries() (int64, error)
	DeleteCountry(id uint) error
	CreateChannel(item *model.Channel) error
	SaveChannel(item *model.Channel) error
	GetChannelByID(id uint) (*model.Channel, error)
	FindChannelByName(name string) (*model.Channel, error)
	FindChannelByPayCode(payCode string) (*model.Channel, error)
	ListChannels(filter store.ChannelListFilter) ([]model.Channel, error)
	DeleteChannel(id uint) error
	CountChannelAccountsByChannelID(channelID uint) (int64, error)
	CreateSiteA(item *model.SiteA) error
	GetSiteAByID(id uint) (*model.SiteA, error)
	FindSiteAByDomain(domain string) (*model.SiteA, error)
	ListSiteAs(filter store.SiteAListFilter) ([]model.SiteA, error)
	BatchUpdateSiteAStatus(ids []uint, status, operator string) error
	CreateSiteB(item *model.SiteB) error
	SaveSiteB(item *model.SiteB) error
	GetSiteBByID(id uint) (*model.SiteB, error)
	GetSiteBsByIDs(ids []uint) ([]model.SiteB, error)
	FindSiteBByDomain(domain string) (*model.SiteB, error)
	ListSiteBs(filter store.SiteBListFilter) ([]model.SiteB, error)
	CreatePlatform(item *model.Platform) error
	FindPlatformByCode(code string) (*model.Platform, error)
	GetPlatformByID(id uint) (*model.Platform, error)
	ListPlatforms() ([]model.Platform, error)
	CreateChannelAccount(item *model.ChannelAccount) error
	SaveChannelAccount(item *model.ChannelAccount) error
	GetChannelAccountByID(id uint) (*model.ChannelAccount, error)
	GetChannelAccountsByIDs(ids []uint) ([]model.ChannelAccount, error)
	FindChannelAccountByChannelAndSiteB(channelID, siteBID uint) (*model.ChannelAccount, error)
	ListChannelAccounts(filter store.ChannelAccountListFilter) ([]model.ChannelAccount, error)
	DeleteChannelAccount(id uint) error
	CountChannelGroupMembersByAccountID(accountID uint) (int64, error)
	CreateChannelGroup(item *model.ChannelGroup) error
	SaveChannelGroup(item *model.ChannelGroup) error
	GetChannelGroupByID(id uint) (*model.ChannelGroup, error)
	FindChannelGroupByCode(code string) (*model.ChannelGroup, error)
	FindChannelGroupByName(name string) (*model.ChannelGroup, error)
	ListChannelGroups(filter store.ChannelGroupListFilter) ([]model.ChannelGroup, error)
	DeleteChannelGroup(id uint) error
	CountChannelGroupMembersByGroupID(groupID uint) (int64, error)
	CountEnabledChannelAccountsByGroupID(groupID uint) (int64, error)
	AddChannelGroupMember(groupID, accountID uint) error
	RemoveChannelGroupMember(groupID, accountID uint) error
	ListChannelGroupMemberAccountIDs(groupID uint) ([]uint, error)
	ListChannelGroupMembersByAccountIDs(accountIDs []uint) ([]model.ChannelGroupMember, error)
	ListChannelGroupMembersByGroupIDs(groupIDs []uint) ([]model.ChannelGroupMember, error)
	ListUsersByType(userType string, filter store.AssignUserListFilter) ([]model.User, error)
	CountChannelAccountsByAssignedUserIDs(userIDs []uint) (map[uint]int64, error)
	CreateStripeWordBank(item *model.StripeWordBank) error
	SaveStripeWordBank(item *model.StripeWordBank) error
	GetStripeWordBankByID(id uint) (*model.StripeWordBank, error)
	FindStripeWordBankByName(name string) (*model.StripeWordBank, error)
	ListStripeWordBanks(filter store.StripeWordBankListFilter) ([]model.StripeWordBank, error)
	DeleteStripeWordBank(id uint) error
	CreateSystemLog(item *model.SystemLog) error
	ListSystemLogs(filter store.SystemLogListFilter) ([]model.SystemLog, error)
	DeleteSystemLogsBefore(before time.Time) error
	CreateLogisticsOrders(items []model.LogisticsOrder) error
	ListLogisticsOrders(filter store.LogisticsOrderListFilter) ([]model.LogisticsOrder, error)
	UpdateLogisticsOrderStatus(ids []uint, status, operator string) (int64, error)
	FindMerchantOrdersForLogistics(merchantID uint, merchantOrders, orderIDs, providerRefs []string, sns []uint) ([]model.Order, error)
	CountEmailServers() (int64, error)
	CreateEmailServer(item *model.EmailServer) error
	SaveEmailServer(item *model.EmailServer) error
	GetEmailServerByID(id uint) (*model.EmailServer, error)
	ListEmailServers() ([]model.EmailServer, error)
	ListEnabledEmailServers() ([]model.EmailServer, error)
	DeleteEmailServer(id uint) error
	CountEmailTemplates() (int64, error)
	CreateEmailTemplate(item *model.EmailTemplate) error
	SaveEmailTemplate(item *model.EmailTemplate) error
	DeleteEmailTemplate(id uint) error
	GetEmailTemplateByID(id uint) (*model.EmailTemplate, error)
	FindEmailTemplateByCode(code string) (*model.EmailTemplate, error)
	ListEmailTemplates() ([]model.EmailTemplate, error)
	ListEnabledEmailTemplates() ([]model.EmailTemplate, error)
	CreateEmailSendRecord(item *model.EmailSendRecord) error
	HasSuccessfulEmailSend(orderID, templateCode string) (bool, error)
	HasSuccessfulOrderEmail(orderID string) (bool, error)
	ListEmailSendRecords(filter store.EmailSendRecordFilter) ([]model.EmailSendRecord, error)
}

// App 业务层入口。各业务方法拆在同包的 auth.go / menu.go / order.go / seed.go。
type App struct {
	store          Store
	authSecret     string
	tokenTTL       time.Duration
	gatewayBaseURL string
	loginGuard     *loginRateLimiter
}

// NewApp 创建业务层。store 一般传入 *store.MySQLStore。
func NewApp(st Store, authSecret string, tokenTTL time.Duration, gatewayBaseURL string) *App {
	return &App{
		store:          st,
		authSecret:     authSecret,
		tokenTTL:       tokenTTL,
		gatewayBaseURL: strings.TrimRight(gatewayBaseURL, "/"),
		loginGuard:     newLoginRateLimiter(),
	}
}
