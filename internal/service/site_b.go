package service

import (
	"errors"
	"math/rand"
	"net"
	"regexp"
	"strings"

	"paymentcenter/internal/model"
	"paymentcenter/internal/store"
)

var (
	ErrSiteBNotFound         = errors.New("site b not found")
	ErrSiteBDomainExists     = errors.New("site b domain exists")
	ErrSiteBDomainInvalid    = errors.New("site b domain invalid")
	ErrSiteBPlatformInvalid  = errors.New("site b platform invalid")
	ErrSiteBFrameworkInvalid = errors.New("site b framework invalid")
)

// SiteBListItem B 站列表行。
type SiteBListItem struct {
	ID             uint   `json:"id"`
	Domain         string `json:"domain"`
	Channel        string `json:"channel"`
	ChannelEnabled bool   `json:"channelEnabled"`
	PlatformID     uint   `json:"platformId"`
	Platform       string `json:"platform"`
	PlatformName   string `json:"platformName"`
	Framework      string `json:"framework"`
	Status         bool   `json:"status"`
	IsFtp          bool   `json:"isFtp"`
	Host           string `json:"host"`
	Account        string `json:"account"`
	Password       string `json:"password"`
	LinkAddress    string `json:"linkAddress"`
	RunDirectory   string `json:"runDirectory"`
	SetupToken     string `json:"setupToken"`
	CodeUpdated    bool   `json:"codeUpdated"`
	CodeUpdatedAt  string `json:"codeUpdatedAt"`
	CodeUpdatedBy  string `json:"codeUpdatedBy"`
	Remark         string `json:"remark"`
	CreatedBy      string `json:"createdBy"`
	CreatedAt      string `json:"createdAt"`
	UpdatedBy      string `json:"updatedBy"`
	UpdatedAt      string `json:"updatedAt"`
}

// SiteBListQuery 列表筛选。
type SiteBListQuery struct {
	ID         *uint
	Domain     string
	Remark     string
	Status     *bool
	PlatformID *uint
}

// CreateSiteBRequest 新增 B 站。
type CreateSiteBRequest struct {
	Domain       string `json:"domain" binding:"required"`
	PlatformID   uint   `json:"platformId" binding:"required"`
	Framework    string `json:"framework"`
	IsFtp        *bool  `json:"isFtp"`
	Host         string `json:"host"`
	Account      string `json:"account"`
	Password     string `json:"password"`
	RunDirectory string `json:"runDirectory"`
	SetupToken   string `json:"setupToken"`
}

// UpdateSiteBRequest 编辑 B 站 FTP 信息。
type UpdateSiteBRequest struct {
	Host       string `json:"host"`
	Account    string `json:"account"`
	Password   string `json:"password"`
	SetupToken string `json:"setupToken"`
}

// SetSiteBStatusRequest 更新 B 站状态。
type SetSiteBStatusRequest struct {
	Status bool `json:"status"`
}

// SiteBGatewayItem B 站网关列表行。
type SiteBGatewayItem struct {
	ID             uint   `json:"id"`
	ChannelName    string `json:"channelName"`
	Status         bool   `json:"status"`
	AccountBound   bool   `json:"accountBound"`
	AccountEnabled bool   `json:"accountEnabled"`
	PaymentMode    string `json:"paymentMode"`
	Remark         string `json:"remark"`
	GatewayURL     string `json:"gatewayUrl"`
}

// ListSiteBs 查询 B 站列表。
func (a *App) ListSiteBs(q SiteBListQuery) ([]SiteBListItem, error) {
	list, err := a.store.ListSiteBs(store.SiteBListFilter{
		ID:         q.ID,
		Domain:     q.Domain,
		Remark:     q.Remark,
		Status:     q.Status,
		PlatformID: q.PlatformID,
	})
	if err != nil {
		return nil, err
	}
	platformMap, err := a.loadPlatformMetaMap()
	if err != nil {
		return nil, err
	}
	platformStatus, err := a.loadPlatformChannelStatusMap()
	if err != nil {
		return nil, err
	}
	out := make([]SiteBListItem, 0, len(list))
	for _, item := range list {
		out = append(out, a.toSiteBListItem(item, platformMap, platformStatus))
	}
	return out, nil
}

// CreateSiteB 新增 B 站。
func (a *App) CreateSiteB(req CreateSiteBRequest, operator string) (*SiteBListItem, error) {
	domain, err := normalizeSiteBDomain(req.Domain)
	if err != nil {
		return nil, err
	}
	platform, err := a.getPlatformByID(req.PlatformID)
	if err != nil {
		return nil, ErrSiteBPlatformInvalid
	}
	framework, err := normalizeSiteBFramework(req.Framework)
	if err != nil {
		return nil, err
	}
	if exist, err := a.store.FindSiteBByDomain(domain); err == nil && exist != nil {
		return nil, ErrSiteBDomainExists
	} else if err != nil && !isNotFound(err) {
		return nil, err
	}
	platformStatus, err := a.loadPlatformChannelStatusMap()
	if err != nil {
		return nil, err
	}
	isFtp := true
	if req.IsFtp != nil {
		isFtp = *req.IsFtp
	}
	runDirectory := strings.TrimSpace(req.RunDirectory)
	if runDirectory == "" {
		if platform.Code == model.PlatformCodeStripe {
			runDirectory, err = a.randomStripeWordBankDirectory()
			if err != nil {
				return nil, err
			}
		} else {
			runDirectory = model.SiteBDefaultRunDirectory
		}
	}
	item := &model.SiteB{
		Domain:         domain,
		PlatformID:     platform.ID,
		Framework:      framework,
		Status:         true,
		ChannelEnabled: platformStatus[platform.ID],
		IsFtp:          isFtp,
		Host:           strings.TrimSpace(req.Host),
		Account:        strings.TrimSpace(req.Account),
		Password:       req.Password,
		RunDirectory:   runDirectory,
		SetupToken:     strings.TrimSpace(req.SetupToken),
		CreatedBy:      operator,
		UpdatedBy:      operator,
	}
	if err := a.store.CreateSiteB(item); err != nil {
		return nil, err
	}
	return a.getSiteBItem(item.ID)
}

// ListSiteBGateways 查询 B 站网关列表：同平台全部通道 + 是否绑定该 B 站账号。
func (a *App) ListSiteBGateways(siteBID uint) ([]SiteBGatewayItem, error) {
	siteB, err := a.store.GetSiteBByID(siteBID)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrSiteBNotFound
		}
		return nil, err
	}
	channels, err := a.store.ListChannels(store.ChannelListFilter{
		PlatformID: &siteB.PlatformID,
	})
	if err != nil {
		return nil, err
	}
	accounts, err := a.store.ListChannelAccounts(store.ChannelAccountListFilter{
		SiteBID: &siteBID,
	})
	if err != nil {
		return nil, err
	}
	accountMap := make(map[uint]model.ChannelAccount, len(accounts))
	for _, account := range accounts {
		accountMap[account.ChannelID] = account
	}
	out := make([]SiteBGatewayItem, 0, len(channels))
	for _, channel := range channels {
		item := SiteBGatewayItem{
			ID:          channel.ID,
			ChannelName: channel.Name,
			Status:      channel.Status == model.ChannelStatusEnabled,
			PaymentMode: channel.PaymentMode,
			Remark:      channel.Remark,
			GatewayURL:  a.BuildGatewayURL(channelPayQueryIdent(channel.Name, channel.PayCode)),
		}
		if account, ok := accountMap[channel.ID]; ok {
			item.AccountBound = true
			item.AccountEnabled = account.Status == model.ChannelAccountStatusEnabled
		}
		out = append(out, item)
	}
	return out, nil
}

// UpdateSiteB 编辑 B 站 FTP 信息。
func (a *App) UpdateSiteB(id uint, req UpdateSiteBRequest, operator string) (*SiteBListItem, error) {
	item, err := a.store.GetSiteBByID(id)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrSiteBNotFound
		}
		return nil, err
	}
	item.Host = strings.TrimSpace(req.Host)
	item.Account = strings.TrimSpace(req.Account)
	item.Password = req.Password
	item.SetupToken = strings.TrimSpace(req.SetupToken)
	item.UpdatedBy = operator
	if err := a.store.SaveSiteB(item); err != nil {
		return nil, err
	}
	return a.getSiteBItem(item.ID)
}

// SetSiteBStatus 更新 B 站启用状态。
func (a *App) SetSiteBStatus(id uint, req SetSiteBStatusRequest, operator string) (*SiteBListItem, error) {
	item, err := a.store.GetSiteBByID(id)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrSiteBNotFound
		}
		return nil, err
	}
	item.Status = req.Status
	item.UpdatedBy = operator
	if err := a.store.SaveSiteB(item); err != nil {
		return nil, err
	}
	return a.getSiteBItem(item.ID)
}

func (a *App) loadPlatformChannelStatusMap() (map[uint]bool, error) {
	channels, err := a.store.ListChannels(store.ChannelListFilter{})
	if err != nil {
		return nil, err
	}
	result := map[uint]bool{}
	for _, channel := range channels {
		if channel.PlatformID == 0 {
			continue
		}
		if channel.Status == model.ChannelStatusEnabled {
			result[channel.PlatformID] = true
		} else if _, ok := result[channel.PlatformID]; !ok {
			result[channel.PlatformID] = false
		}
	}
	return result, nil
}

func (a *App) getSiteBItem(id uint) (*SiteBListItem, error) {
	item, err := a.store.GetSiteBByID(id)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrSiteBNotFound
		}
		return nil, err
	}
	platformMap, err := a.loadPlatformMetaMap()
	if err != nil {
		return nil, err
	}
	platformStatus, err := a.loadPlatformChannelStatusMap()
	if err != nil {
		return nil, err
	}
	out := a.toSiteBListItem(*item, platformMap, platformStatus)
	return &out, nil
}

func (a *App) toSiteBListItem(item model.SiteB, platformMap map[uint]model.Platform, platformStatus map[uint]bool) SiteBListItem {
	platformCode := ""
	platformName := ""
	if platform, ok := platformMap[item.PlatformID]; ok {
		platformCode = platform.Code
		platformName = platform.Name
	}
	channelEnabled := platformStatus[item.PlatformID]
	codeUpdatedAt := ""
	if item.CodeUpdatedAt != nil && !item.CodeUpdatedAt.IsZero() {
		codeUpdatedAt = item.CodeUpdatedAt.Format("2006-01-02 15:04:05")
	}
	out := SiteBListItem{
		ID:             item.ID,
		Domain:         item.Domain,
		Channel:        platformCode,
		ChannelEnabled: channelEnabled,
		PlatformID:     item.PlatformID,
		Platform:       platformCode,
		PlatformName:   platformName,
		Framework:      item.Framework,
		Status:         item.Status,
		IsFtp:          item.IsFtp,
		Host:           item.Host,
		Account:        item.Account,
		Password:       item.Password,
		LinkAddress:    buildSiteBLinkAddress(item.Host, item.Account, item.Password),
		RunDirectory:   item.RunDirectory,
		SetupToken:     item.SetupToken,
		CodeUpdated:    a.siteBListCodeUpdated(item, codeUpdatedAt != ""),
		CodeUpdatedAt:  codeUpdatedAt,
		CodeUpdatedBy:  item.CodeUpdatedBy,
		Remark:         item.Remark,
		CreatedBy:      item.CreatedBy,
		CreatedAt:      item.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedBy:      item.UpdatedBy,
		UpdatedAt:      item.UpdatedAt.Format("2006-01-02 15:04:05"),
	}
	if siteBUsesSaaSCheck(&item) && !out.CodeUpdated {
		out.CodeUpdatedAt = ""
		out.CodeUpdatedBy = ""
	}
	return out
}

func (a *App) siteBListCodeUpdated(item model.SiteB, stamped bool) bool {
	if !stamped {
		return false
	}
	if siteBUsesSaaSCheck(&item) {
		return a.saasSiteBWebhookReady(item.ID)
	}
	return true
}

func buildSiteBLinkAddress(host, account, password string) string {
	host = strings.TrimSpace(host)
	account = strings.TrimSpace(account)
	password = strings.TrimSpace(password)
	if host == "" && account == "" && password == "" {
		return "ftp://:@"
	}
	return formatSiteBLinkHost(host)
}

func formatSiteBLinkHost(host string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return ""
	}
	lower := strings.ToLower(host)
	if strings.HasPrefix(lower, "https://") {
		return host
	}
	if strings.HasPrefix(lower, "http://") {
		return "https://" + host[len("http://"):]
	}
	return "https://" + host
}

var siteBDomainPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

func normalizeSiteBDomain(domain string) (string, error) {
	domain = strings.TrimSpace(strings.ToLower(domain))
	domain = strings.TrimPrefix(domain, "https://")
	domain = strings.TrimPrefix(domain, "http://")
	domain = strings.TrimSuffix(domain, "/")
	if !isSafeSiteBHost(domain) {
		return "", ErrSiteBDomainInvalid
	}
	return domain, nil
}

func isSafeSiteBHost(domain string) bool {
	domain = strings.TrimSpace(strings.ToLower(domain))
	domain = strings.TrimPrefix(domain, "https://")
	domain = strings.TrimPrefix(domain, "http://")
	domain = strings.TrimSuffix(domain, "/")
	if domain == "" || len(domain) > 191 {
		return false
	}
	if strings.ContainsAny(domain, "/?#@: ") {
		return false
	}
	if net.ParseIP(domain) != nil {
		return false
	}
	return siteBDomainPattern.MatchString(domain)
}

func normalizeSiteBFramework(framework string) (string, error) {
	switch strings.TrimSpace(framework) {
	case "", model.SiteBFrameworkOther:
		return model.SiteBFrameworkOther, nil
	case model.SiteBFrameworkWordPress, model.SiteBFrameworkOpenCart, model.SiteBFrameworkSaaS:
		return strings.TrimSpace(framework), nil
	default:
		return "", ErrSiteBFrameworkInvalid
	}
}

func (a *App) randomStripeWordBankDirectory() (string, error) {
	list, err := a.store.ListStripeWordBanks(store.StripeWordBankListFilter{
		ConfigItem: model.StripeWordBankConfigDirectory,
	})
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return model.SiteBDefaultRunDirectory, nil
	}
	return list[rand.Intn(len(list))].Name, nil
}
