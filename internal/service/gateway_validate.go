package service

import (
	"errors"
	"strings"

	"paymentcenter/internal/model"
)

// validateGatewayMerchant 校验商户密钥与状态。
func (a *App) validateGatewayMerchant(secretKey string) (*model.Merchant, error) {
	secretKey = strings.TrimSpace(secretKey)
	if secretKey == "" {
		return nil, ErrGatewayMerchantInvalid
	}
	merchant, err := a.store.FindMerchantBySecretKey(secretKey)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrGatewayMerchantInvalid
		}
		return nil, err
	}
	if merchant.Status != model.MerchantStatusEnabled {
		return nil, ErrGatewayMerchantInvalid
	}
	return merchant, nil
}

// validateGatewaySiteA 校验 A 站。Api-Token 已解析为商户；domain 来自 /pay 的 domain。
// 商户为自动审核时：已有站点只校验归属，没有则按域名推断框架写入已审核 A 站。
func (a *App) validateGatewaySiteA(merchant *model.Merchant, merchantSite string) (string, error) {
	siteDomain, err := normalizeSiteADomain(merchantSite)
	if err != nil {
		return "", ErrGatewaySiteInvalid
	}
	siteA, err := a.store.FindSiteAByDomain(siteDomain)
	if err != nil && !isNotFound(err) {
		return "", err
	}
	if err == nil && siteA != nil {
		if siteA.MerchantID != merchant.ID {
			return "", ErrGatewaySiteInvalid
		}
		if siteA.Status == model.SiteAStatusDisabled {
			return "", ErrGatewaySiteInvalid
		}
		if merchant.AuditSiteA == model.MerchantAuditSiteAAuto {
			return siteDomain, nil
		}
		if siteA.Status != model.SiteAStatusAudited {
			return "", ErrGatewaySiteInvalid
		}
		return siteDomain, nil
	}
	if merchant.AuditSiteA != model.MerchantAuditSiteAAuto {
		return "", ErrGatewaySiteInvalid
	}
	if err := a.autoRegisterAuditedSiteA(merchant, siteDomain); err != nil {
		return "", err
	}
	return siteDomain, nil
}

// autoRegisterAuditedSiteA 自动审核商户首次支付时录入 A 站。
// unicepay.com 后缀记为 saas，其余默认 shopyy。
func (a *App) autoRegisterAuditedSiteA(merchant *model.Merchant, domain string) error {
	operator := strings.TrimSpace(merchant.Account)
	if operator == "" {
		operator = "gateway"
	}
	item := &model.SiteA{
		MerchantID: merchant.ID,
		Domain:     domain,
		Framework:  autoRegisterSiteAFramework(domain),
		Status:     model.SiteAStatusAudited,
		CreatedBy:  operator,
		UpdatedBy:  operator,
	}
	if err := a.store.CreateSiteA(item); err != nil {
		exist, findErr := a.store.FindSiteAByDomain(domain)
		if findErr != nil {
			return err
		}
		if exist.MerchantID != merchant.ID {
			return ErrGatewaySiteInvalid
		}
	}
	return nil
}

func autoRegisterSiteAFramework(domain string) string {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "unicepay.com" || strings.HasSuffix(domain, ".unicepay.com") {
		return model.SiteAFrameworkSaaS
	}
	return model.SiteAFrameworkShopyy
}

// validateGatewayChannel 校验通道与平台是否可用。
func (a *App) validateGatewayChannel(channel *model.Channel) (*model.Platform, error) {
	if channel.Status != model.ChannelStatusEnabled {
		return nil, ErrGatewayChannelDisabled
	}
	platform, err := a.getPlatformByID(channel.PlatformID)
	if err != nil {
		if errors.Is(err, ErrChannelPlatformInvalid) {
			return nil, ErrGatewayPlatformUnsupported
		}
		return nil, err
	}
	return platform, nil
}

// validateGatewayAccount 按平台校验通道账号配置是否完整。
func validateGatewayAccount(platform *model.Platform, account *model.ChannelAccount) error {
	switch platform.Code {
	case model.PlatformCodeStripe:
		if _, err := requireStripeSecretKey(account); err != nil {
			return err
		}
		if _, err := requireStripeWebhookSecret(account); err != nil {
			return err
		}
		return nil
	default:
		return ErrGatewayPlatformUnsupported
	}
}

// requireStripeSecretKey 取通道账号 Stripe Secret Key（private_key），未配置则报错。
func requireStripeSecretKey(account *model.ChannelAccount) (string, error) {
	if account == nil {
		return "", ErrGatewayAccountStripeKeyMissing
	}
	key := strings.TrimSpace(account.PrivateKey)
	if key == "" {
		return "", ErrGatewayAccountStripeKeyMissing
	}
	return key, nil
}

// requireStripeWebhookSecret 取通道账号 Stripe Webhook Secret（web_secret），未配置则报错。
func requireStripeWebhookSecret(account *model.ChannelAccount) (string, error) {
	if account == nil {
		return "", ErrGatewayAccountWebhookSecretMissing
	}
	secret := strings.TrimSpace(account.WebSecret)
	if secret == "" {
		return "", ErrGatewayAccountWebhookSecretMissing
	}
	return secret, nil
}
