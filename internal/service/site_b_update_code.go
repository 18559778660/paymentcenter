package service

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"paymentcenter/internal/model"
	"paymentcenter/internal/store"
)

var (
	ErrSiteBUpdateCodeIDsInvalid = errors.New("site b update code ids invalid")
)

var siteBHTTPClient = &http.Client{
	Timeout: 30 * time.Second,
	Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	},
}

// UpdateSiteBCodeRequest 批量更新代码。
type UpdateSiteBCodeRequest struct {
	IDs []uint `json:"ids" binding:"required"`
}

// UpdateSiteBCodeResult 单个 B 站更新代码结果。
type UpdateSiteBCodeResult struct {
	ID      uint   `json:"id"`
	Domain  string `json:"domain"`
	OK      bool   `json:"ok"`
	Deploy  string `json:"deploy"`
	Webhook string `json:"webhook"`
	Message string `json:"message"`
}

// winMode1Response 壳包 top.php/win.php?mode=1 的返回。
type winMode1Response struct {
	Code json.RawMessage `json:"code"`
	Msg  string          `json:"msg"`
	Dir  string          `json:"dir"`
}

// siteBWebhookResponse 壳包 {运行目录}/stripe/webhook.php 的返回。
type siteBWebhookResponse struct {
	Code json.RawMessage `json:"code"`
	Data json.RawMessage `json:"data"`
	Msg  string          `json:"msg"`
}

// UpdateSiteBCode 后台「更新代码」：对勾选的 B 站先部署壳包配置，再按绑定账号创建 Stripe webhook。
func (a *App) UpdateSiteBCode(req UpdateSiteBCodeRequest, operator string) ([]UpdateSiteBCodeResult, error) {
	ids := uniquePositiveIDs(req.IDs)
	if len(ids) == 0 {
		return nil, ErrSiteBUpdateCodeIDsInvalid
	}
	out := make([]UpdateSiteBCodeResult, 0, len(ids))
	for _, id := range ids {
		out = append(out, a.updateOneSiteBCode(id, operator))
	}
	return out, nil
}

// updateOneSiteBCode 处理单个 B 站：组 config → 调 mode=1 部署 → 调 webhook.php 创建回调。
func (a *App) updateOneSiteBCode(id uint, operator string) UpdateSiteBCodeResult {
	result := UpdateSiteBCodeResult{ID: id}
	siteB, err := a.store.GetSiteBByID(id)
	if err != nil {
		if isNotFound(err) {
			result.Message = "B站不存在"
			return result
		}
		result.Message = err.Error()
		return result
	}
	result.Domain = siteB.Domain
	if !isSafeSiteBHost(siteB.Domain) {
		result.Message = "B站域名无效，拒绝请求外部地址"
		return result
	}
	if a.siteBCodeLocked(siteB) {
		result.Message = "已更新过代码，不允许重复操作"
		return result
	}

	platform, err := a.getPlatformByID(siteB.PlatformID)
	if err != nil {
		result.Message = "通道平台无效"
		return result
	}
	if siteBUsesSaaSCheck(siteB) {
		result = a.updateOneSiteBSaaSSetup(siteB, platform, operator)
	} else {
		config, usedWords, err := a.buildSiteBShellConfig(siteB, platform)
		if err != nil {
			result.Message = err.Error()
			return result
		}

		deployMsg, deployOutcome := a.deploySiteBShell(siteB, config, operator)
		result.Deploy = deployMsg
		switch deployOutcome {
		case shellDeployFailed:
			result.Message = deployMsg
			return result
		case shellDeployOK:
			if len(usedWords) > 0 {
				a.bumpStripeWordBankUsage(usedWords, operator)
			}
		case shellDeployAlreadyExists:
			// 目录已改过名：不再写新 config，读 B 站现有 webhook_url 补登，避免抽新路径建多条 webhook。
			existing, fetchMsg, err := a.fetchSiteBShellConfig(siteB, operator)
			result.Deploy = joinSiteBUpdateMessages(deployMsg, fetchMsg)
			if err != nil {
				result.Message = result.Deploy
				return result
			}
			config = existing
		}

		webhookMsg, webhookOK := a.registerSiteBStripeWebhook(siteB, platform, config, operator)
		result.Webhook = webhookMsg
		result.OK = webhookOK
		result.Message = joinSiteBUpdateMessages(result.Deploy, webhookMsg)
	}
	if result.OK {
		if err := a.markSiteBCodeUpdated(siteB, operator); err != nil {
			result.OK = false
			result.Message = joinSiteBUpdateMessages(result.Message, "记录已更新状态失败: "+err.Error())
		}
	}
	return result
}

func siteBCodeAlreadyUpdated(siteB *model.SiteB) bool {
	return siteB != nil && siteB.CodeUpdatedAt != nil && !siteB.CodeUpdatedAt.IsZero()
}

// siteBCodeLocked 壳包：更新成功即锁。saas：打过标且绑定账号上已有 whsec_ 即锁（与账号启停无关）。
func (a *App) siteBCodeLocked(siteB *model.SiteB) bool {
	if !siteBCodeAlreadyUpdated(siteB) {
		return false
	}
	if siteBUsesSaaSCheck(siteB) {
		return a.saasSiteBWebhookReady(siteB.ID)
	}
	return true
}

// saasSiteBWebhookReady 该 B 是否已有 Stripe webhook 密钥。不看账号启停，避免关账号后显示未更新、锁被打开。
func (a *App) saasSiteBWebhookReady(siteBID uint) bool {
	accounts, err := a.store.ListChannelAccounts(store.ChannelAccountListFilter{SiteBID: &siteBID})
	if err != nil {
		return false
	}
	for _, account := range accounts {
		if strings.HasPrefix(strings.TrimSpace(account.WebSecret), "whsec_") {
			return true
		}
	}
	return false
}

func (a *App) markSiteBCodeUpdated(siteB *model.SiteB, operator string) error {
	now := time.Now()
	siteB.CodeUpdatedAt = &now
	siteB.CodeUpdatedBy = operator
	siteB.UpdatedBy = operator
	return a.store.SaveSiteB(siteB)
}

// buildSiteBShellConfig 组装 POST 给 mode=1 的 config.php 字段。
// dir 用后台运行目录；webhook_url / 各回调路径从单词库抽，抽完返回本次用过的词以便加使用次数。
func (a *App) buildSiteBShellConfig(siteB *model.SiteB, platform *model.Platform) (map[string]string, []model.StripeWordBank, error) {
	dir := strings.Trim(strings.TrimSpace(siteB.RunDirectory), "/")
	if dir == "" {
		dir = model.SiteBDefaultRunDirectory
	}
	used := map[string]struct{}{dir: {}}
	picked := make([]model.StripeWordBank, 0, 8)

	webhookURL, word, err := a.pickStripeWordBank(model.StripeWordBankConfigWebhook, used, "/webhook_page")
	if err != nil {
		return nil, nil, err
	}
	if word != nil {
		picked = append(picked, *word)
	}

	refundURL, word, err := a.pickStripeWordBank(model.StripeWordBankConfigRefund, used, "/refund_page")
	if err != nil {
		return nil, nil, err
	}
	if word != nil {
		picked = append(picked, *word)
	}

	callbackKeys := []string{"form_url", "jump_url", "return_url", "cancel_url", "notify_url"}
	callbackPads := []string{"/form_page", "/jump_page", "/return_page", "/cancel_page", "/notify_page"}
	config := map[string]string{
		"dir":            dir,
		"channel":        strings.ToLower(strings.TrimSpace(platform.Code)),
		"invoice":        "invoice",
		"page":           "page",
		"order_no":       "order_no",
		"order_id":       "order_id",
		"webhook_url":    webhookURL,
		"invoice_prefix": "ORD",
		"invoice_length": "15",
		"invoice_tag":    "5",
		"type":           "0",
		"meta_data":      "",
		"refund_url":     refundURL,
	}
	for i, key := range callbackKeys {
		value, word, err := a.pickStripeWordBank(model.StripeWordBankConfigCallback, used, callbackPads[i])
		if err != nil {
			return nil, nil, err
		}
		config[key] = value
		if word != nil {
			picked = append(picked, *word)
		}
	}
	return config, picked, nil
}

const saasCheckURL = "/topwin/check"

// updateOneSiteBSaaSSetup saas「更新代码」：先 ① 写配置，再 ④ 登记 Stripe 回调（不查手续费）。
func (a *App) updateOneSiteBSaaSSetup(siteB *model.SiteB, platform *model.Platform, operator string) UpdateSiteBCodeResult {
	result := UpdateSiteBCodeResult{ID: siteB.ID, Domain: siteB.Domain}
	if strings.TrimSpace(siteB.SetupToken) == "" {
		result.Message = "saas B 未填写接入凭证"
		return result
	}
	config, usedWords, err := a.buildSiteBSaaSSetupConfig(siteB, platform)
	if err != nil {
		result.Message = err.Error()
		return result
	}
	deployMsg, deployOK, wroteConfig := a.deploySiteBSaaSSetup(siteB, config, operator)
	result.Deploy = deployMsg
	if deployOK && wroteConfig && len(usedWords) > 0 {
		a.bumpStripeWordBankUsage(usedWords, operator)
	}
	if !deployOK {
		result.Message = deployMsg
		return result
	}
	webhookMsg, webhookCreated := a.registerSiteBSaaSWebhook(siteB, platform, config, operator)
	result.Webhook = webhookMsg
	result.OK = webhookCreated
	result.Message = joinSiteBUpdateMessages(deployMsg, webhookMsg)
	return result
}

// buildSiteBSaaSSetupConfig 组装 saas ① 字段：只发文档内置项，不含壳包写死的账单字段。
func (a *App) buildSiteBSaaSSetupConfig(siteB *model.SiteB, platform *model.Platform) (map[string]string, []model.StripeWordBank, error) {
	dir := strings.Trim(strings.TrimSpace(siteB.RunDirectory), "/")
	if dir == "" {
		dir = model.SiteBDefaultRunDirectory
	}
	used := map[string]struct{}{dir: {}}
	picked := make([]model.StripeWordBank, 0, 8)

	webhookURL, word, err := a.pickStripeWordBank(model.StripeWordBankConfigWebhook, used, "/webhook")
	if err != nil {
		return nil, nil, err
	}
	if word != nil {
		picked = append(picked, *word)
	}

	refundURL, word, err := a.pickStripeWordBank(model.StripeWordBankConfigRefund, used, "/"+dir+"/refund")
	if err != nil {
		return nil, nil, err
	}
	if word != nil {
		picked = append(picked, *word)
	}

	callbackKeys := []string{"form_url", "jump_url", "return_url", "cancel_url", "notify_url"}
	callbackPads := []string{"/form", "/jump", "/return", "/cancel", "/notify"}
	paymentCode, err := a.saasPaymentCode(siteB, platform)
	if err != nil {
		return nil, nil, err
	}
	config := map[string]string{
		"payment_code": paymentCode,
		"channel":      strings.ToLower(strings.TrimSpace(platform.Code)),
		"dir":          dir,
		"invoice":      "invoice",
		"page":         "page",
		"check_url":    saasCheckURL,
		"webhook_url":  saasPublicPath(webhookURL, "/"+dir+"/webhook"),
		"refund_url":   saasPublicPath(refundURL, "/"+dir+"/refund"),
	}
	for i, key := range callbackKeys {
		value, word, err := a.pickStripeWordBank(model.StripeWordBankConfigCallback, used, callbackPads[i])
		if err != nil {
			return nil, nil, err
		}
		config[key] = saasPublicPath(value, "/"+dir+callbackPads[i])
		if word != nil {
			picked = append(picked, *word)
		}
	}
	return config, picked, nil
}

func (a *App) saasPaymentCode(siteB *model.SiteB, platform *model.Platform) (string, error) {
	if fallback := strings.ToLower(strings.TrimSpace(platform.Code)); siteB == nil {
		return fallback, nil
	}
	siteBID := siteB.ID
	accounts, err := a.store.ListChannelAccounts(store.ChannelAccountListFilter{SiteBID: &siteBID})
	if err != nil {
		return "", err
	}
	pick := func(enabledOnly bool) string {
		for i := range accounts {
			account := accounts[i]
			if enabledOnly && account.Status != model.ChannelAccountStatusEnabled {
				continue
			}
			channel, err := a.store.GetChannelByID(account.ChannelID)
			if err != nil || channel == nil {
				continue
			}
			ident := channelPayQueryIdent(channel.Name, channel.PayCode)
			if ident != "" {
				return ident
			}
		}
		return ""
	}
	if ident := pick(true); ident != "" {
		return ident, nil
	}
	if ident := pick(false); ident != "" {
		return ident, nil
	}
	return strings.ToLower(strings.TrimSpace(platform.Code)), nil
}

func saasPublicPath(raw, fallback string) string {
	path := strings.TrimSpace(raw)
	if path == "" {
		path = fallback
	}
	path = strings.ReplaceAll(path, "\\", "/")
	if !strings.HasPrefix(path, "/") {
		path = "/" + strings.TrimPrefix(path, "/")
	}
	if strings.Contains(strings.ToLower(path), ".php") {
		path = fallback
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
	}
	return path
}

func (a *App) deploySiteBSaaSSetup(siteB *model.SiteB, config map[string]string, operator string) (string, bool, bool) {
	body, err := json.Marshal(config)
	if err != nil {
		return "组装配置失败: " + err.Error(), false, false
	}
	target := siteBPublicURL(siteB.Domain, "/api/public/topwin-b/setup")
	respBody, err := postSiteBJSONWithToken(target, siteB.SetupToken, body)
	if err != nil {
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionSaaSSetup, target, string(body), "", "配置写入失败: "+err.Error(), false)
		return "配置写入失败: " + err.Error(), false, false
	}
	var raw struct {
		Code json.RawMessage `json:"code"`
		Msg  string          `json:"msg"`
	}
	if err := json.Unmarshal(respBody, &raw); err != nil {
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionSaaSSetup, target, string(body), string(respBody), "配置写入返回不是 JSON", false)
		return "配置写入返回不是 JSON: " + truncateNotifyBody(respBody), false, false
	}
	code, _ := parseFlexibleInt(raw.Code)
	if code != 1 {
		msg := strings.TrimSpace(raw.Msg)
		if msg == "" {
			msg = truncateNotifyBody(respBody)
		}
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionSaaSSetup, target, string(body), string(respBody), "配置写入失败: "+msg, false)
		return "配置写入失败: " + msg, false, false
	}
	msg := strings.TrimSpace(raw.Msg)
	if msg == "" {
		msg = "B 站路由配置已保存"
	}
	a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionSaaSSetup, target, string(body), string(respBody), msg, true)
	return msg + "；已发送 " + string(body), true, true
}

// registerSiteBSaaSWebhook saas ④ 注册 Stripe 回调，不传 is_fee。
func (a *App) registerSiteBSaaSWebhook(siteB *model.SiteB, platform *model.Platform, config map[string]string, operator string) (string, bool) {
	if platform == nil || strings.ToLower(strings.TrimSpace(platform.Code)) != model.PlatformCodeStripe {
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionSaaSWebhook, "", "", "", "非 Stripe，跳过 webhook", true)
		return "非 Stripe，跳过 webhook", false
	}
	siteBID := siteB.ID
	accounts, err := a.store.ListChannelAccounts(store.ChannelAccountListFilter{SiteBID: &siteBID})
	if err != nil {
		return "查询通道账号失败: " + err.Error(), false
	}
	enabled := make([]model.ChannelAccount, 0, len(accounts))
	for _, account := range accounts {
		if account.Status != model.ChannelAccountStatusEnabled {
			continue
		}
		if strings.TrimSpace(account.PrivateKey) == "" {
			continue
		}
		enabled = append(enabled, account)
	}
	if len(enabled) == 0 {
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionSaaSWebhook, "", "", "", "未绑定带私钥的通道账号，跳过 webhook", false)
		return "未绑定带私钥的通道账号，跳过 webhook", false
	}

	webhookPath := strings.TrimSpace(config["webhook_url"])
	if webhookPath == "" {
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionSaaSWebhook, "", "", "", "缺少 webhook_url，无法登记回调", false)
		return "缺少 webhook_url，无法登记回调", false
	}
	callbackURL := siteBPublicURL(siteB.Domain, webhookPath)
	defaultPayCode := strings.TrimSpace(config["payment_code"])
	target := siteBPublicURL(siteB.Domain, "/api/public/topwin-b/webhook")

	msgs := make([]string, 0, len(enabled))
	ok := true
	for i := range enabled {
		account := enabled[i]
		payCode := defaultPayCode
		if channel, err := a.store.GetChannelByID(account.ChannelID); err == nil && channel != nil {
			if ident := channelPayQueryIdent(channel.Name, channel.PayCode); ident != "" {
				payCode = ident
			}
		}
		msg, createdOK := a.createSaaSStripeWebhook(siteB, operator, &account, siteB.SetupToken, target, payCode, callbackURL)
		msgs = append(msgs, fmt.Sprintf("账号%d %s", account.ID, msg))
		if !createdOK {
			ok = false
		}
	}
	return strings.Join(msgs, "；"), ok
}

func stripeSandboxMode(skSecret string) string {
	key := strings.TrimSpace(skSecret)
	switch {
	case strings.HasPrefix(key, "sk_test_"):
		return "test"
	case strings.HasPrefix(key, "sk_live_"):
		return "live"
	default:
		return ""
	}
}

// createSaaSStripeWebhook 调 saas ④ 登记 Stripe webhook，拿回 wb_secret 写进通道账号。
func (a *App) createSaaSStripeWebhook(siteB *model.SiteB, operator string, account *model.ChannelAccount, setupToken, target, paymentCode, callbackURL string) (string, bool) {
	sk := strings.TrimSpace(account.PrivateKey)
	body := map[string]string{
		"payment_code": paymentCode,
		"sk_secret":    sk,
		"callback_url": callbackURL,
	}
	if mode := stripeSandboxMode(sk); mode != "" {
		body["is_sandbox"] = mode
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return "组装 webhook 参数失败", false
	}
	finish := func(msg string, ok bool, resp string) (string, bool) {
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionSaaSWebhook, target, string(payload), resp, msg, ok)
		return msg, ok
	}
	respBody, err := postSiteBJSONWithToken(target, setupToken, payload)
	if err != nil {
		return finish("请求失败: "+err.Error(), false, "")
	}
	var raw siteBWebhookResponse
	if err := json.Unmarshal(respBody, &raw); err != nil {
		return finish("返回不是 JSON: "+truncateNotifyBody(respBody), false, string(respBody))
	}
	code, _ := parseFlexibleInt(raw.Code)
	secret := saasWebhookSecret(raw.Data)
	dataText := rawJSONToTrimmedString(raw.Data)
	if code == 1 {
		if strings.HasPrefix(secret, "whsec_") {
			account.WebSecret = secret
			if err := a.store.SaveChannelAccount(account); err != nil {
				return finish("已创建但保存密钥失败: "+err.Error(), false, string(respBody))
			}
			return finish("已创建并保存 webhook 密钥", true, string(respBody))
		}
		if strings.HasPrefix(dataText, "whsec_") {
			account.WebSecret = dataText
			if err := a.store.SaveChannelAccount(account); err != nil {
				return finish("已创建但保存密钥失败: "+err.Error(), false, string(respBody))
			}
			return finish("已创建并保存 webhook 密钥", true, string(respBody))
		}
		return finish("已创建但未返回 whsec", false, string(respBody))
	}
	fail := strings.TrimSpace(raw.Msg)
	if fail == "" {
		fail = dataText
	}
	if fail == "" {
		fail = truncateNotifyBody(respBody)
	}
	return finish("创建失败: "+fail, false, string(respBody))
}

func saasWebhookSecret(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var obj struct {
		WBSecret string `json:"wb_secret"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		return strings.TrimSpace(obj.WBSecret)
	}
	return ""
}

// pickStripeWordBank 从指定配置项（webhook链接 / 回调路径等）里抽一个未用过的词，优先用得少的；没有则用 fallback。
func (a *App) pickStripeWordBank(configItem string, used map[string]struct{}, fallback string) (string, *model.StripeWordBank, error) {
	list, err := a.store.ListStripeWordBanks(store.StripeWordBankListFilter{ConfigItem: configItem})
	if err != nil {
		return "", nil, err
	}
	sorted := append([]model.StripeWordBank(nil), list...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].UsageCount != sorted[j].UsageCount {
			return sorted[i].UsageCount < sorted[j].UsageCount
		}
		return sorted[i].ID < sorted[j].ID
	})
	for i := range sorted {
		name := strings.TrimSpace(sorted[i].Name)
		if name == "" {
			continue
		}
		if _, exists := used[name]; exists {
			continue
		}
		if _, exists := used[strings.Trim(name, "/")]; exists {
			continue
		}
		used[name] = struct{}{}
		used[strings.Trim(name, "/")] = struct{}{}
		item := sorted[i]
		return name, &item, nil
	}
	fallback = strings.TrimSpace(fallback)
	used[fallback] = struct{}{}
	used[strings.Trim(fallback, "/")] = struct{}{}
	return fallback, nil, nil
}

// bumpStripeWordBankUsage 部署成功后给本次抽中的单词使用次数 +1。
func (a *App) bumpStripeWordBankUsage(items []model.StripeWordBank, operator string) {
	for i := range items {
		item := items[i]
		item.UsageCount++
		item.UpdatedBy = operator
		_ = a.store.SaveStripeWordBank(&item)
	}
}

type shellDeployOutcome int

const (
	shellDeployFailed shellDeployOutcome = iota
	shellDeployOK
	shellDeployAlreadyExists // stripe_deal 已不在（目录已改名），可读现有 config 补登 webhook
)

// deploySiteBShell POST 整份 config 到 B 站 top.php?mode=1（没有再试 win.php）。
// code=1 改名成功；「运行目录有误」表示目录已存在，需改读现有 config；其它失败直接停。
func (a *App) deploySiteBShell(siteB *model.SiteB, config map[string]string, operator string) (string, shellDeployOutcome) {
	body, err := json.Marshal(config)
	if err != nil {
		return "组装配置失败: " + err.Error(), shellDeployFailed
	}
	entries := []struct {
		name string
		path string
	}{
		{name: "top.php", path: "/top.php?mode=1"},
		{name: "win.php", path: "/win.php?mode=1"},
	}
	lastErr := ""
	lastTarget := ""
	for _, entry := range entries {
		target := siteBPublicURL(siteB.Domain, entry.path)
		lastTarget = target
		respBody, err := postSiteBJSON(target, body)
		if err != nil {
			lastErr = err.Error()
			a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionShellDeploy, target, string(body), "", entry.name+" 请求失败: "+err.Error(), false)
			continue
		}
		msg, outcome, reachable := parseWinMode1Response(respBody, config["dir"])
		okLog := outcome == shellDeployOK || outcome == shellDeployAlreadyExists
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionShellDeploy, target, string(body), string(respBody), entry.name+"："+msg, okLog && reachable)
		if !reachable {
			lastErr = msg
			continue
		}
		return entry.name + "：" + msg, outcome
	}
	if lastErr == "" {
		lastErr = "top.php / win.php 均不可用"
	}
	a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionShellDeploy, lastTarget, string(body), "", "部署请求失败: "+lastErr, false)
	return "部署请求失败: " + lastErr, shellDeployFailed
}

// parseWinMode1Response 解析 mode=1。成功只认 code=1；「运行目录有误」表示已改名可补登；其它失败。
func parseWinMode1Response(respBody []byte, fallbackDir string) (msg string, outcome shellDeployOutcome, reachable bool) {
	var raw winMode1Response
	if err := json.Unmarshal(respBody, &raw); err != nil {
		return "部署返回不是 JSON: " + truncateNotifyBody(respBody), shellDeployFailed, false
	}
	code, _ := parseFlexibleInt(raw.Code)
	if code == 1 {
		dir := strings.TrimSpace(raw.Dir)
		if dir == "" {
			dir = fallbackDir
		}
		return "已运行，目录 " + dir, shellDeployOK, true
	}
	text := strings.TrimSpace(raw.Msg)
	if text == "" {
		text = truncateNotifyBody(respBody)
	}
	if strings.Contains(text, "运行目录有误") {
		return "运行目录已存在，改为读取现有配置补登 webhook", shellDeployAlreadyExists, true
	}
	return "部署失败: " + text, shellDeployFailed, true
}

// fetchSiteBSaaSConfig 调 saas ③ GET /api/public/topwin-b/config 读取线上配置（含 refund_url）。
func (a *App) fetchSiteBSaaSConfig(siteB *model.SiteB, operator string) (map[string]string, string, error) {
	if siteB == nil {
		return nil, "saas B 为空", fmt.Errorf("saas B 为空")
	}
	token := strings.TrimSpace(siteB.SetupToken)
	if token == "" {
		return nil, "saas B 未填写接入凭证", fmt.Errorf("saas B 未填写接入凭证")
	}
	paymentCode := "stripe"
	if platform, err := a.getPlatformByID(siteB.PlatformID); err == nil && platform != nil {
		if code, err := a.saasPaymentCode(siteB, platform); err == nil && strings.TrimSpace(code) != "" {
			paymentCode = strings.TrimSpace(code)
		} else if fallback := strings.ToLower(strings.TrimSpace(platform.Code)); fallback != "" {
			paymentCode = fallback
		}
	}
	target := siteBPublicURL(siteB.Domain, "/api/public/topwin-b/config?payment_code="+url.QueryEscape(paymentCode))
	respBody, err := getSiteBWithToken(target, token)
	if err != nil {
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionOrderRefund, target, "", "",
			"saas 读取配置失败: "+err.Error(), false)
		return nil, "saas 读取配置失败: " + err.Error(), err
	}
	cfg, err := parseSaaSConfigResponse(respBody)
	if err != nil {
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionOrderRefund, target, "", string(respBody),
			"saas 读取配置失败: "+err.Error(), false)
		return nil, "saas 读取配置失败: " + err.Error(), err
	}
	msg := "已读取 saas 配置"
	if path := strings.TrimSpace(cfg["refund_url"]); path != "" {
		msg += " refund_url=" + path
	}
	a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionOrderRefund, target, "payment_code="+paymentCode, string(respBody), msg, true)
	return cfg, msg, nil
}

func parseSaaSConfigResponse(respBody []byte) (map[string]string, error) {
	var raw struct {
		Code json.RawMessage        `json:"code"`
		Msg  string                 `json:"msg"`
		Data map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &raw); err != nil {
		return nil, fmt.Errorf("配置返回不是 JSON: %s", truncateNotifyBody(respBody))
	}
	code, _ := parseFlexibleInt(raw.Code)
	if code != 1 {
		msg := strings.TrimSpace(raw.Msg)
		if msg == "" {
			msg = truncateNotifyBody(respBody)
		}
		return nil, fmt.Errorf("%s", msg)
	}
	if len(raw.Data) == 0 {
		return nil, fmt.Errorf("配置 data 为空")
	}
	out := make(map[string]string, len(raw.Data))
	for key, value := range raw.Data {
		switch v := value.(type) {
		case string:
			out[key] = v
		case nil:
			out[key] = ""
		default:
			b, err := json.Marshal(v)
			if err != nil {
				out[key] = fmt.Sprint(v)
			} else {
				out[key] = strings.Trim(string(b), `"`)
			}
		}
	}
	return out, nil
}

func getSiteBWithToken(target, setupToken string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "payment-center")
	req.Header.Set("X-Topwin-Setup-Token", strings.TrimSpace(setupToken))
	resp, err := siteBHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateNotifyBody(body))
	}
	return body, nil
}

// fetchSiteBShellConfig 调壳包 mode=2 读取运行目录下已有 config.php（含 webhook_url）。
func (a *App) fetchSiteBShellConfig(siteB *model.SiteB, operator string) (map[string]string, string, error) {
	dir := strings.Trim(strings.TrimSpace(siteB.RunDirectory), "/")
	if dir == "" {
		dir = model.SiteBDefaultRunDirectory
	}
	entries := []struct {
		name string
		path string
	}{
		{name: "top.php", path: "/top.php?mode=2&dir=" + url.QueryEscape(dir)},
		{name: "win.php", path: "/win.php?mode=2&dir=" + url.QueryEscape(dir)},
	}
	lastErr := ""
	lastTarget := ""
	for _, entry := range entries {
		target := siteBPublicURL(siteB.Domain, entry.path)
		lastTarget = target
		respBody, err := getSiteB(target)
		if err != nil {
			lastErr = err.Error()
			a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionShellDeploy, target, "", "", entry.name+" 读取配置失败: "+err.Error(), false)
			continue
		}
		cfg, err := parseShellConfigResponse(respBody)
		if err != nil {
			lastErr = err.Error()
			a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionShellDeploy, target, "", string(respBody), entry.name+"："+err.Error(), false)
			continue
		}
		webhookURL := strings.TrimSpace(cfg["webhook_url"])
		if webhookURL == "" {
			lastErr = "现有配置缺少 webhook_url"
			a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionShellDeploy, target, "", string(respBody), entry.name+"："+lastErr, false)
			continue
		}
		msg := "已读取现有配置 webhook_url=" + webhookURL
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionShellDeploy, target, "", string(respBody), entry.name+"："+msg, true)
		return cfg, msg, nil
	}
	if lastErr == "" {
		lastErr = "top.php / win.php 均不可读配置"
	}
	a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionShellDeploy, lastTarget, "", "", "读取现有配置失败: "+lastErr, false)
	return nil, "读取现有配置失败: " + lastErr, fmt.Errorf("%s", lastErr)
}

func parseShellConfigResponse(respBody []byte) (map[string]string, error) {
	var raw map[string]interface{}
	if err := json.Unmarshal(respBody, &raw); err != nil {
		return nil, fmt.Errorf("配置返回不是 JSON: %s", truncateNotifyBody(respBody))
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("配置为空")
	}
	out := make(map[string]string, len(raw))
	for key, value := range raw {
		switch v := value.(type) {
		case string:
			out[key] = v
		case nil:
			out[key] = ""
		default:
			b, err := json.Marshal(v)
			if err != nil {
				out[key] = fmt.Sprint(v)
			} else {
				out[key] = strings.Trim(string(b), `"`)
			}
		}
	}
	return out, nil
}

func getSiteB(target string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "payment-center")
	resp, err := siteBHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateNotifyBody(body))
	}
	return body, nil
}

// registerSiteBStripeWebhook 对该 B 站每个已启用且有私钥的通道账号，请求壳包去 Stripe 登记 webhook。
func (a *App) registerSiteBStripeWebhook(siteB *model.SiteB, platform *model.Platform, config map[string]string, operator string) (string, bool) {
	if platform == nil || strings.ToLower(strings.TrimSpace(platform.Code)) != model.PlatformCodeStripe {
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionShellWebhook, "", "", "", "非 Stripe，跳过 webhook", true)
		return "非 Stripe，跳过 webhook", true
	}
	siteBID := siteB.ID
	accounts, err := a.store.ListChannelAccounts(store.ChannelAccountListFilter{SiteBID: &siteBID})
	if err != nil {
		return "查询通道账号失败: " + err.Error(), false
	}
	enabled := make([]model.ChannelAccount, 0, len(accounts))
	for _, account := range accounts {
		if account.Status != model.ChannelAccountStatusEnabled {
			continue
		}
		if strings.TrimSpace(account.PrivateKey) == "" {
			continue
		}
		enabled = append(enabled, account)
	}
	if len(enabled) == 0 {
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionShellWebhook, "", "", "", "未绑定带私钥的通道账号，跳过 webhook", false)
		return "未绑定带私钥的通道账号，跳过 webhook", true
	}

	// 创建接口打正在跑的目录，不跟部署 body 里的 dir（避免改名目标尚未有 webhook.php）。
	dir := strings.Trim(strings.TrimSpace(siteB.RunDirectory), "/")
	if dir == "" {
		dir = model.SiteBDefaultRunDirectory
	}
	// webhookPath：Stripe 要 POST 的伪装路径，来自单词库 webhook链接，例如 /hook。
	webhookPath := strings.TrimSpace(config["webhook_url"])
	if !strings.HasPrefix(webhookPath, "/") {
		webhookPath = "/" + strings.TrimPrefix(webhookPath, "/")
	}
	callbackURL := siteBPublicURL(siteB.Domain, webhookPath)                  // 登记到 Stripe 的完整回调地址
	webhookAPI := siteBPublicURL(siteB.Domain, "/"+dir+"/stripe/webhook.php") // 壳包里真正调 Stripe API 的 PHP

	msgs := make([]string, 0, len(enabled))
	ok := true
	for i := range enabled {
		account := enabled[i]
		msg, createdOK := a.createStripeWebhookForAccount(siteB, operator, &account, webhookAPI, callbackURL)
		msgs = append(msgs, fmt.Sprintf("账号%d %s", account.ID, msg))
		if !createdOK {
			ok = false
		}
	}
	return strings.Join(msgs, "；"), ok
}

// createStripeWebhookForAccount 用该账号私钥 sk_secret 调 B 站 webhook.php。
// 新建成功会返回 whsec_ 并写回通道账号；Stripe 上已有相同 callback_url 则不覆盖密钥。
func (a *App) createStripeWebhookForAccount(siteB *model.SiteB, operator string, account *model.ChannelAccount, webhookAPI, callbackURL string) (string, bool) {
	payload, err := json.Marshal(map[string]string{
		"sk_secret":    strings.TrimSpace(account.PrivateKey),
		"callback_url": callbackURL,
	})
	if err != nil {
		return "组装 webhook 参数失败", false
	}
	finish := func(msg string, ok bool, resp string) (string, bool) {
		a.appendSiteBHTTPLog(siteB, operator, model.SystemLogActionShellWebhook, webhookAPI, string(payload), resp, msg, ok)
		return msg, ok
	}
	respBody, err := postSiteBJSON(webhookAPI, payload)
	if err != nil {
		return finish("请求失败: "+err.Error(), false, "")
	}
	var raw siteBWebhookResponse
	if err := json.Unmarshal(respBody, &raw); err != nil {
		return finish("返回不是 JSON: "+truncateNotifyBody(respBody), false, string(respBody))
	}
	code, _ := parseFlexibleInt(raw.Code)
	dataText := rawJSONToTrimmedString(raw.Data)
	if code == 1 {
		secret := strings.TrimSpace(dataText)
		if strings.HasPrefix(secret, "whsec_") {
			account.WebSecret = secret
			if err := a.store.SaveChannelAccount(account); err != nil {
				return finish("已创建但保存密钥失败: "+err.Error(), false, string(respBody))
			}
			return finish("已创建并保存 webhook 密钥", true, string(respBody))
		}
		return finish("已创建但未返回 whsec", false, string(respBody))
	}
	if strings.Contains(dataText, "已经创建过") {
		return finish("Stripe 上已有该回调", true, string(respBody))
	}
	if dataText == "" {
		dataText = strings.TrimSpace(raw.Msg)
	}
	if dataText == "" {
		dataText = truncateNotifyBody(respBody)
	}
	return finish("创建失败: "+dataText, false, string(respBody))
}

func postSiteBJSONWithToken(target, setupToken string, payload []byte) ([]byte, error) {
	req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(string(payload)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "payment-center")
	req.Header.Set("X-Topwin-Setup-Token", strings.TrimSpace(setupToken))
	resp, err := siteBHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateNotifyBody(body))
	}
	return body, nil
}

// postSiteBJSON POST JSON 到 B 站，忽略 TLS 证书校验。
func postSiteBJSON(target string, payload []byte) ([]byte, error) {
	return postSiteBJSONWithAPIToken(target, "", payload)
}

// postSiteBJSONWithAPIToken POST JSON；saas 退款等场景可带 api-token（原订单 access_token）。
func postSiteBJSONWithAPIToken(target, apiToken string, payload []byte) ([]byte, error) {
	req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(string(payload)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "payment-center")
	if token := strings.TrimSpace(apiToken); token != "" {
		req.Header.Set("api-token", token)
		req.Header.Set("Api-Token", token)
	}
	resp, err := siteBHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateNotifyBody(body))
	}
	return body, nil
}

// siteBPublicURL 把 B 站域名和路径拼成 https 地址。
func siteBPublicURL(domain, path string) string {
	domain = strings.TrimSpace(strings.ToLower(domain))
	domain = strings.TrimPrefix(domain, "https://")
	domain = strings.TrimPrefix(domain, "http://")
	domain = strings.Trim(domain, "/")
	if path == "" {
		return "https://" + domain
	}
	if strings.Contains(path, "?") {
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		return "https://" + domain + path
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return "https://" + domain + path
}

// uniquePositiveIDs 去掉 0 和重复的 B 站 ID，保持原顺序。
func uniquePositiveIDs(ids []uint) []uint {
	seen := make(map[uint]struct{}, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// joinSiteBUpdateMessages 把部署、webhook 等提示拼成一条给前端。
func joinSiteBUpdateMessages(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return strings.Join(out, "；")
}

// rawJSONToTrimmedString 把接口 data 字段（字符串或其它 JSON）收成纯文本。
func rawJSONToTrimmedString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var asString string
	if err := json.Unmarshal(raw, &asString); err == nil {
		return strings.TrimSpace(asString)
	}
	return strings.TrimSpace(string(raw))
}
