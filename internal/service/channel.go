package service

import (
	"errors"
	"fmt"
	"strings"

	"paymentcenter/internal/model"
	"paymentcenter/internal/store"
)

var (
	ErrChannelNotFound              = errors.New("channel not found")
	ErrChannelNameExists            = errors.New("channel name exists")
	ErrChannelNameInvalid           = errors.New("channel name invalid")
	ErrChannelInterceptRangeInvalid = errors.New("channel intercept range invalid")
	ErrChannelSuccessSettingInvalid = errors.New("channel success setting invalid")
	ErrChannelPlatformInvalid       = errors.New("channel platform invalid")
	ErrChannelHasAccounts           = errors.New("channel has accounts")
	ErrChannelPayCodeExists         = errors.New("channel pay code exists")
)

// ChannelListItem 通道列表行，字段与前端 ChannelRow 对齐。
type ChannelListItem struct {
	ID                uint     `json:"id"`
	Name              string   `json:"name"`
	PlatformID        uint     `json:"platformId"`
	Platform          string   `json:"platform"`
	PlatformName      string   `json:"platformName"`
	PackageName       string   `json:"packageName"`
	PackageURL        string   `json:"packageUrl"`
	TotalAmount       float64  `json:"totalAmount"`
	Balance           float64  `json:"balance"`
	DailyOrderLimit   int      `json:"dailyOrderLimit"`
	DailyAmountLimit  float64  `json:"dailyAmountLimit"`
	DailyRecvCount    int      `json:"dailyRecvCount"`
	DailyRecvAmount   float64  `json:"dailyRecvAmount"`
	InterceptCurrency string   `json:"interceptCurrency"`
	InterceptMax      float64  `json:"interceptMax"`
	InterceptMin      float64  `json:"interceptMin"`
	Status            bool     `json:"status"`
	PaymentMode       string   `json:"paymentMode"`
	GatewayURL        string   `json:"gatewayUrl"`
	SuccessMode       string   `json:"successMode"`
	Countries         []string `json:"countries"`
	Currencies        []string `json:"currencies"`
	Remark            string   `json:"remark"`
	SettleRate        int      `json:"settleRate"`
	SiteBGroup        string   `json:"siteBGroup"`
	ChannelCode       string   `json:"channelCode"`
	PayCode           string   `json:"payCode"`
	OrderNoMode       string   `json:"orderNoMode"`
	ProductInfo       string   `json:"productInfo"`
	ReturnVerify      string   `json:"returnVerify"`
	OldCustomerDays   int      `json:"oldCustomerDays"`
	PayParams         string   `json:"payParams"`
	ReturnIPWhitelist string   `json:"returnIpWhitelist"`
	PayFrequency      int      `json:"payFrequency"`
	FailCount         int      `json:"failCount"`
	SuccessCount      int      `json:"successCount"`
	FailAutoClose     int      `json:"failAutoClose"`
	MutualHoldAmount  float64  `json:"mutualHoldAmount"`
	AmountLimitMode   string   `json:"amountLimitMode"`
	CalcCurrency      string   `json:"calcCurrency"`
	AllowCountries    []string `json:"allowCountries"`
	PreferCountries   []string `json:"preferCountries"`
	DisableCountries  []string `json:"disableCountries"`
	AllowCardTypes    []string `json:"allowCardTypes"`
	DisableCardTypes  []string `json:"disableCardTypes"`
	DisableCardBrands []string `json:"disableCardBrands"`
	Mixers            []string `json:"mixers"`
	CollectRule       string   `json:"collectRule"`
	ShipRange         string   `json:"shipRange"`
	Sort              int      `json:"sort"`
	AutoShip          bool     `json:"autoShip"`
	ReturnKeywords    string   `json:"returnKeywords"`
	DisableBrandWords string   `json:"disableBrandWords"`
	AccountCount      int      `json:"accountCount"`
	CreatedBy         string   `json:"createdBy"`
	CreatedAt         string   `json:"createdAt"`
	UpdatedBy         string   `json:"updatedBy"`
	UpdatedAt         string   `json:"updatedAt"`
}

// ChannelListQuery 列表筛选。
type ChannelListQuery struct {
	ID   *uint
	Name string
}

// CreateChannelRequest 新增通道。
type CreateChannelRequest struct {
	Name              string `json:"name" binding:"required"`
	PlatformID        uint   `json:"platformId" binding:"required"`
	PaymentMode       string `json:"paymentMode"`
	SiteBGroup        string `json:"siteBGroup"`
	OrderNoMode       string `json:"orderNoMode"`
	SettleRate        int    `json:"settleRate"`
	PayParams         string `json:"payParams"`
	ProductInfo       string `json:"productInfo"`
	ChannelCode       string `json:"channelCode"`
	PayCode           string `json:"payCode"`
	ReturnVerify      string `json:"returnVerify"`
	OldCustomerDays   int    `json:"oldCustomerDays"`
	ReturnIPWhitelist string `json:"returnIpWhitelist"`
}

// UpdateChannelRequest 编辑通道信息。
type UpdateChannelRequest struct {
	Name              string   `json:"name" binding:"required"`
	PayCode           string   `json:"payCode"`
	PaymentMode       string   `json:"paymentMode"`
	Mixers            []string `json:"mixers"`
	SettleRate        int      `json:"settleRate"`
	Remark            string   `json:"remark"`
	ReturnIPWhitelist string   `json:"returnIpWhitelist"`
	DisableBrandWords string   `json:"disableBrandWords"`
	CollectRule       string   `json:"collectRule"`
	ShipRange         string   `json:"shipRange"`
	OrderNoMode       string   `json:"orderNoMode"`
	Sort              int      `json:"sort"`
	ProductInfo       string   `json:"productInfo"`
	ReturnVerify      string   `json:"returnVerify"`
	OldCustomerDays   int      `json:"oldCustomerDays"`
	AutoShip          bool     `json:"autoShip"`
	ReturnKeywords    string   `json:"returnKeywords"`
}

// UpdateChannelLimitsRequest 限制配置。
type UpdateChannelLimitsRequest struct {
	ChannelCode       string   `json:"channelCode"`
	DailyAmountLimit  float64  `json:"dailyAmountLimit"`
	PayFrequency      int      `json:"payFrequency"`
	FailCount         int      `json:"failCount"`
	AmountLimitMode   string   `json:"amountLimitMode"`
	InterceptMax      float64  `json:"interceptMax"`
	Currencies        []string `json:"currencies"`
	AllowCountries    []string `json:"allowCountries"`
	AllowCardTypes    []string `json:"allowCardTypes"`
	DisableCardBrands []string `json:"disableCardBrands"`
	DailyOrderLimit   int      `json:"dailyOrderLimit"`
	MutualHoldAmount  float64  `json:"mutualHoldAmount"`
	SuccessCount      int      `json:"successCount"`
	FailAutoClose     int      `json:"failAutoClose"`
	CalcCurrency      string   `json:"calcCurrency"`
	InterceptMin      float64  `json:"interceptMin"`
	PreferCountries   []string `json:"preferCountries"`
	DisableCountries  []string `json:"disableCountries"`
	DisableCardTypes  []string `json:"disableCardTypes"`
}

// ListChannels 通道列表。
func (a *App) ListChannels(q ChannelListQuery) ([]ChannelListItem, error) {
	list, err := a.store.ListChannels(store.ChannelListFilter{
		ID:   q.ID,
		Name: q.Name,
	})
	if err != nil {
		return nil, err
	}
	platformMap, err := a.loadPlatformMetaMap()
	if err != nil {
		return nil, err
	}
	out := make([]ChannelListItem, 0, len(list))
	for _, item := range list {
		row, err := a.buildChannelListItem(item, platformMap)
		if err != nil {
			return nil, err
		}
		out = append(out, *row)
	}
	return a.applyChannelRemain(out), nil
}

// CreateChannel 新增通道。
func (a *App) CreateChannel(req CreateChannelRequest, operator string) (*ChannelListItem, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrChannelNameInvalid
	}
	if exist, err := a.store.FindChannelByName(name); err == nil && exist != nil {
		return nil, ErrChannelNameExists
	} else if err != nil && !isNotFound(err) {
		return nil, err
	}
	if err := a.ensureChannelPayCodeAvailable(req.PayCode, 0); err != nil {
		return nil, err
	}
	platform, err := a.getPlatformByID(req.PlatformID)
	if err != nil {
		return nil, err
	}
	item := &model.Channel{
		Name:              name,
		PlatformID:        platform.ID,
		PackageName:       "",
		DailyOrderLimit:   0,
		DailyAmountLimit:  0,
		InterceptCurrency: "USD",
		InterceptMax:      0,
		InterceptMin:      0,
		Status:            model.ChannelStatusEnabled,
		PaymentMode:       defaultString(req.PaymentMode, "local"),
		Remark:            "",
		SettleRate:        normalizeChannelSettleRate(req.SettleRate),
		SiteBGroup:        strings.TrimSpace(req.SiteBGroup),
		ChannelCode:       strings.TrimSpace(req.ChannelCode),
		PayCode:           strings.TrimSpace(req.PayCode),
		OrderNoMode:       defaultString(req.OrderNoMode, "site"),
		ProductInfo:       defaultString(req.ProductInfo, "kezhan"),
		ReturnVerify:      defaultString(req.ReturnVerify, "verify"),
		OldCustomerDays:   req.OldCustomerDays,
		PayParams:         req.PayParams,
		ReturnIPWhitelist: req.ReturnIPWhitelist,
		PayFrequency:      0,
		FailCount:         0,
		SuccessCount:      0,
		FailAutoClose:     0,
		MutualHoldAmount:  0,
		AmountLimitMode:   "reset",
		CalcCurrency:      "USD",
		AllowCountries:    model.StringList{},
		PreferCountries:   model.StringList{},
		DisableCountries:  model.StringList{},
		AllowCardTypes:    model.StringList{},
		DisableCardTypes:  model.StringList{},
		DisableCardBrands: model.StringList{},
		Countries:         model.StringList{},
		Currencies:        model.StringList{},
		Mixers:            model.StringList{},
		CollectRule:       "random",
		ShipRange:         "40-50",
		Sort:              1,
		AutoShip:          true,
		ReturnKeywords:    "",
		DisableBrandWords: "",
		CreatedBy:         operator,
		UpdatedBy:         operator,
	}
	if err := a.store.CreateChannel(item); err != nil {
		return nil, err
	}
	return a.buildChannelListItemWithRemain(*item, nil)
}

// UpdateChannel 编辑通道信息。
func (a *App) UpdateChannel(id uint, req UpdateChannelRequest, operator string) (*ChannelListItem, error) {
	item, err := a.store.GetChannelByID(id)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrChannelNotFound
		}
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrChannelNameInvalid
	}
	if name != item.Name {
		if exist, err := a.store.FindChannelByName(name); err == nil && exist != nil && exist.ID != item.ID {
			return nil, ErrChannelNameExists
		} else if err != nil && !isNotFound(err) {
			return nil, err
		}
	}
	if err := a.ensureChannelPayCodeAvailable(req.PayCode, item.ID); err != nil {
		return nil, err
	}
	item.Name = name
	item.PayCode = strings.TrimSpace(req.PayCode)
	item.PaymentMode = defaultString(req.PaymentMode, item.PaymentMode)
	item.Mixers = model.StringList(req.Mixers)
	item.SettleRate = normalizeChannelSettleRate(req.SettleRate)
	item.Remark = strings.TrimSpace(req.Remark)
	item.ReturnIPWhitelist = req.ReturnIPWhitelist
	item.DisableBrandWords = req.DisableBrandWords
	item.CollectRule = defaultString(req.CollectRule, "random")
	shipRange := strings.TrimSpace(req.ShipRange)
	if shipRange == "" {
		shipRange = "40-50"
	}
	item.ShipRange = shipRange
	item.OrderNoMode = defaultString(req.OrderNoMode, "site")
	item.Sort = req.Sort
	if item.Sort <= 0 {
		item.Sort = 1
	}
	item.ProductInfo = defaultString(req.ProductInfo, "kezhan")
	item.ReturnVerify = defaultString(req.ReturnVerify, "verify")
	item.OldCustomerDays = req.OldCustomerDays
	item.AutoShip = req.AutoShip
	item.ReturnKeywords = req.ReturnKeywords
	item.UpdatedBy = operator
	if err := a.store.SaveChannel(item); err != nil {
		return nil, err
	}
	return a.buildChannelListItemWithRemain(*item, nil)
}

// UpdateChannelLimits 更新限制配置。
func (a *App) UpdateChannelLimits(id uint, req UpdateChannelLimitsRequest, operator string) (*ChannelListItem, error) {
	item, err := a.store.GetChannelByID(id)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrChannelNotFound
		}
		return nil, err
	}
	if err := validateInterceptRange(req.InterceptMin, req.InterceptMax); err != nil {
		return nil, err
	}
	if err := validateSuccessSetting(req.PayFrequency, req.SuccessCount, req.FailCount, item.OldCustomerDays); err != nil {
		return nil, err
	}
	item.DailyAmountLimit = req.DailyAmountLimit
	item.PayFrequency = req.PayFrequency
	item.FailCount = req.FailCount
	item.AmountLimitMode = defaultString(req.AmountLimitMode, "reset")
	item.InterceptMax = req.InterceptMax
	item.Currencies = model.StringList(req.Currencies)
	item.AllowCountries = model.StringList(req.AllowCountries)
	item.Countries = model.StringList(req.AllowCountries)
	item.AllowCardTypes = model.StringList(req.AllowCardTypes)
	item.DisableCardBrands = model.StringList(req.DisableCardBrands)
	item.DailyOrderLimit = req.DailyOrderLimit
	item.MutualHoldAmount = req.MutualHoldAmount
	item.SuccessCount = req.SuccessCount
	item.FailAutoClose = req.FailAutoClose
	calcCurrency := defaultString(req.CalcCurrency, "USD")
	item.CalcCurrency = calcCurrency
	item.InterceptCurrency = calcCurrency
	item.InterceptMin = req.InterceptMin
	item.PreferCountries = model.StringList(req.PreferCountries)
	item.DisableCountries = model.StringList(req.DisableCountries)
	item.DisableCardTypes = model.StringList(req.DisableCardTypes)
	item.UpdatedBy = operator
	if err := a.store.SaveChannel(item); err != nil {
		return nil, err
	}
	return a.buildChannelListItemWithRemain(*item, nil)
}

// SetChannelStatus 启用/禁用通道。
func (a *App) SetChannelStatus(id uint, enabled bool, operator string) (*ChannelListItem, error) {
	item, err := a.store.GetChannelByID(id)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrChannelNotFound
		}
		return nil, err
	}
	status := model.ChannelStatusDisabled
	if enabled {
		status = model.ChannelStatusEnabled
	}
	item.Status = status
	item.UpdatedBy = operator
	if err := a.store.SaveChannel(item); err != nil {
		return nil, err
	}
	return a.buildChannelListItemWithRemain(*item, nil)
}

// DeleteChannel 删除通道，仍有关联通道账号时不允许删除。
func (a *App) DeleteChannel(id uint) error {
	item, err := a.store.GetChannelByID(id)
	if err != nil {
		if isNotFound(err) {
			return ErrChannelNotFound
		}
		return err
	}
	count, err := a.store.CountChannelAccountsByChannelID(id)
	if err != nil {
		return err
	}
	if count > 0 {
		return ErrChannelHasAccounts
	}
	if err := a.store.DeleteChannel(id); err != nil {
		return err
	}
	removeChannelPackageAssets(id, item.PackageName)
	return nil
}

func (a *App) buildChannelListItem(item model.Channel, platformMap map[uint]model.Platform) (*ChannelListItem, error) {
	if platformMap == nil {
		var err error
		platformMap, err = a.loadPlatformMetaMap()
		if err != nil {
			return nil, err
		}
	}
	count, err := a.store.CountChannelAccountsByChannelID(item.ID)
	if err != nil {
		return nil, err
	}
	out := a.toChannelListItem(item, platformMap)
	out.AccountCount = int(count)
	a.fillChannelDailyRecv(&out)
	return &out, nil
}

func (a *App) buildChannelListItemWithRemain(item model.Channel, platformMap map[uint]model.Platform) (*ChannelListItem, error) {
	row, err := a.buildChannelListItem(item, platformMap)
	if err != nil {
		return nil, err
	}
	filled := a.applyChannelRemain([]ChannelListItem{*row})
	return &filled[0], nil
}

// toChannelListItem 转换通道列表项。
func (a *App) toChannelListItem(item model.Channel, platformMap map[uint]model.Platform) ChannelListItem {
	countries := []string(item.Countries)
	if len(countries) == 0 {
		countries = []string(item.AllowCountries)
	}
	platformCode := ""
	platformName := ""
	if platform, ok := platformMap[item.PlatformID]; ok {
		platformCode = platform.Code
		platformName = platform.Name
	}
	_, packageName, packageOK := lookupChannelPackage(item, platformCode)
	packageURL := ""
	if packageOK {
		packageURL = fmt.Sprintf("/api/channels/%d/package", item.ID)
	}
	return ChannelListItem{
		ID:                item.ID,
		Name:              item.Name,
		PlatformID:        item.PlatformID,
		Platform:          platformCode,
		PlatformName:      platformName,
		PackageName:       packageName,
		PackageURL:        packageURL,
		TotalAmount:       0,
		Balance:           0,
		DailyOrderLimit:   item.DailyOrderLimit,
		DailyAmountLimit:  item.DailyAmountLimit,
		DailyRecvCount:    0,
		DailyRecvAmount:   0,
		InterceptCurrency: item.InterceptCurrency,
		InterceptMax:      item.InterceptMax,
		InterceptMin:      item.InterceptMin,
		Status:            item.Status == model.ChannelStatusEnabled,
		PaymentMode:       item.PaymentMode,
		GatewayURL:        a.BuildGatewayURL(channelPayQueryIdent(item.Name, item.PayCode)),
		SuccessMode:       resolveSuccessMode(item.PayFrequency, item.SuccessCount, item.FailCount),
		Countries:         countries,
		Currencies:        []string(item.Currencies),
		Remark:            item.Remark,
		SettleRate:        item.SettleRate,
		SiteBGroup:        item.SiteBGroup,
		ChannelCode:       item.ChannelCode,
		PayCode:           item.PayCode,
		OrderNoMode:       item.OrderNoMode,
		ProductInfo:       item.ProductInfo,
		ReturnVerify:      item.ReturnVerify,
		OldCustomerDays:   item.OldCustomerDays,
		PayParams:         item.PayParams,
		ReturnIPWhitelist: item.ReturnIPWhitelist,
		PayFrequency:      item.PayFrequency,
		FailCount:         item.FailCount,
		SuccessCount:      item.SuccessCount,
		FailAutoClose:     item.FailAutoClose,
		MutualHoldAmount:  item.MutualHoldAmount,
		AmountLimitMode:   item.AmountLimitMode,
		CalcCurrency:      item.CalcCurrency,
		AllowCountries:    []string(item.AllowCountries),
		PreferCountries:   []string(item.PreferCountries),
		DisableCountries:  []string(item.DisableCountries),
		AllowCardTypes:    []string(item.AllowCardTypes),
		DisableCardTypes:  []string(item.DisableCardTypes),
		DisableCardBrands: []string(item.DisableCardBrands),
		Mixers:            []string(item.Mixers),
		CollectRule:       item.CollectRule,
		ShipRange:         item.ShipRange,
		Sort:              item.Sort,
		AutoShip:          item.AutoShip,
		ReturnKeywords:    item.ReturnKeywords,
		DisableBrandWords: item.DisableBrandWords,
		CreatedBy:         item.CreatedBy,
		CreatedAt:         item.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedBy:         item.UpdatedBy,
		UpdatedAt:         item.UpdatedAt.Format("2006-01-02 15:04:05"),
	}
}

func validateInterceptRange(min, max float64) error {
	if min > max {
		return ErrChannelInterceptRangeInvalid
	}
	return nil
}

func resolveSuccessMode(payFrequency, successCount, failCount int) string {
	if payFrequency > 0 && (successCount > 0 || failCount > 0) {
		return "limited"
	}
	return "unlimited"
}

func (a *App) ensureChannelPayCodeAvailable(payCode string, excludeID uint) error {
	payCode = strings.TrimSpace(payCode)
	if payCode == "" {
		return nil
	}
	exist, err := a.store.FindChannelByPayCode(payCode)
	if err != nil {
		if isNotFound(err) {
			return nil
		}
		return err
	}
	if exist != nil && exist.ID != excludeID {
		return ErrChannelPayCodeExists
	}
	return nil
}

func validateSuccessSetting(payFrequency, successCount, failCount, oldCustomerDays int) error {
	hasFrequency := payFrequency > 0
	hasCount := successCount > 0 || failCount > 0
	if hasFrequency && !hasCount {
		return ErrChannelSuccessSettingInvalid
	}
	if hasCount && !hasFrequency {
		return ErrChannelSuccessSettingInvalid
	}
	if (hasFrequency || hasCount) && oldCustomerDays <= 0 {
		return ErrChannelSuccessSettingInvalid
	}
	return nil
}

func defaultString(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func defaultInt(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	return value
}
