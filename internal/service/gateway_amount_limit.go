package service

import (
	"fmt"
	"math"
	"strings"

	"paymentcenter/internal/model"
)

// amountLimitMoneyEpsilon 金额比较容差（约半美分）。
// 订单金额是浮点，120.0000001 这种不能当成超过 120。
const amountLimitMoneyEpsilon = 0.005

// amountLimitRule 一层金额限制。通道 / 账号 / 分组字段相同，比较时先折到 CalcCurrency。
type amountLimitRule struct {
	Source       string  // 日志来源：通道 / 通道账号 / 通道分组
	Mode         string  // reset 超过上限按上限扣；intercept 超限直接失败
	Min          float64 // 最低金额，0 表示不限制
	Max          float64 // 最高金额，0 表示不限制
	CalcCurrency string  // 和订单金额比较时使用的货币
}

func amountLimitRuleFromChannel(ch *model.Channel) amountLimitRule {
	if ch == nil {
		return amountLimitRule{}
	}
	return amountLimitRule{
		Source:       "通道",
		Mode:         ch.AmountLimitMode,
		Min:          ch.InterceptMin,
		Max:          ch.InterceptMax,
		CalcCurrency: firstNonEmpty(ch.CalcCurrency, ch.InterceptCurrency, "USD"),
	}
}

func amountLimitRuleFromAccount(account *model.ChannelAccount) amountLimitRule {
	if account == nil {
		return amountLimitRule{}
	}
	return amountLimitRule{
		Source:       "通道账号",
		Mode:         account.AmountLimitMode,
		Min:          account.InterceptMin,
		Max:          account.InterceptMax,
		CalcCurrency: firstNonEmpty(account.CalcCurrency, account.InterceptCurrency, "USD"),
	}
}

func amountLimitRuleFromGroup(group *model.ChannelGroup) amountLimitRule {
	if group == nil {
		return amountLimitRule{}
	}
	return amountLimitRule{
		Source:       "通道分组",
		Mode:         group.AmountLimitMode,
		Min:          group.InterceptMin,
		Max:          group.InterceptMax,
		CalcCurrency: firstNonEmpty(group.CalcCurrency, "USD"),
	}
}

// enabled 最高、最低都是 0 时这层不生效。
func (r amountLimitRule) enabled() bool {
	return r.Source != "" && (r.Max > 0 || r.Min > 0)
}

// mode 未填或无法识别时按重置处理。
func (r amountLimitRule) mode() string {
	if strings.EqualFold(strings.TrimSpace(r.Mode), "intercept") {
		return "intercept"
	}
	return "reset"
}

const (
	enableGroupAmountLimit   = false // 后续打开：?group= 走分组限额
	enableAccountAmountLimit = false // 后续打开：叠加上抽中账号的限额
)

// collectAmountLimitRules 组装嵌套限额：分组 → 通道 → 账号，按顺序一道道砍金额。
// 目前只启用通道；?group= 进线先不套通道，避免和后续分组规则混在一起。
func collectAmountLimitRules(route *gatewayRoute) []amountLimitRule {
	if route == nil {
		return nil
	}
	rules := make([]amountLimitRule, 0, 3)
	if enableGroupAmountLimit && route.Group != nil {
		rules = append(rules, amountLimitRuleFromGroup(route.Group))
	}
	if route.Group == nil && route.Channel != nil {
		rules = append(rules, amountLimitRuleFromChannel(route.Channel))
	}
	if enableAccountAmountLimit && route.Account != nil {
		rules = append(rules, amountLimitRuleFromAccount(route.Account))
	}
	return rules
}

// applyAmountLimits 按规则依次限制金额。返回发给 B / Stripe 的最小货币单位金额。
func (a *App) applyAmountLimits(amountMinor int64, payCurrency string, rules []amountLimitRule) (int64, string, error) {
	var logs []string
	current := amountMinor
	for _, rule := range rules {
		if !rule.enabled() {
			continue
		}
		next, logMsg, err := a.applyAmountLimitRule(current, payCurrency, rule)
		if err != nil {
			return 0, "", err
		}
		current = next
		if logMsg != "" {
			logs = append(logs, logMsg)
		}
	}
	if len(logs) == 0 {
		return current, "", nil
	}
	out := logs[0]
	for i := 1; i < len(logs); i++ {
		out += "；" + logs[i]
	}
	return current, out, nil
}

// applyAmountLimitRule 把订单金额折到计算货币再比 min/max，改完折回支付货币。
func (a *App) applyAmountLimitRule(amountMinor int64, payCurrency string, rule amountLimitRule) (int64, string, error) {
	payCurrency = strings.TrimSpace(payCurrency)
	payMajor := roundMoney2(stripeMinorToMajor(amountMinor, payCurrency))
	calcCurrency := strings.ToUpper(strings.TrimSpace(rule.CalcCurrency))
	if calcCurrency == "" {
		calcCurrency = "USD"
	}
	calcMajor := roundMoney2(a.convertMajorAmount(payMajor, payCurrency, calcCurrency))
	mode := rule.mode()
	nextCalc, err := applyAmountLimitOnMajor(calcMajor, rule.Min, rule.Max, mode)
	if err != nil {
		return 0, "", fmt.Errorf("%w: %s%s", ErrGatewayAmountIntercepted, rule.Source, err.Error())
	}
	if math.Abs(nextCalc-calcMajor) < amountLimitMoneyEpsilon {
		return amountMinor, "", nil
	}
	nextPay := roundMoney2(a.convertMajorAmount(nextCalc, calcCurrency, payCurrency))
	nextMinor, convErr := majorAmountToStripeMinor(nextPay, payCurrency)
	if convErr != nil {
		return 0, "", convErr
	}
	return nextMinor, fmt.Sprintf("%s金额限制重置：%.2f %s -> %.2f %s",
		rule.Source, payMajor, strings.ToUpper(payCurrency), nextPay, strings.ToUpper(payCurrency)), nil
}

// applyAmountLimitOnMajor 在计算货币主单位上比上下限。
// intercept：超限失败。reset：超过最高改成最高，低于最低改成最低。
func applyAmountLimitOnMajor(amount, min, max float64, mode string) (float64, error) {
	amount = roundMoney2(amount)
	if max > 0 && amount > max+amountLimitMoneyEpsilon {
		if mode == "intercept" {
			return 0, fmt.Errorf("超过最大金额 %.2f", max)
		}
		amount = roundMoney2(max)
	}
	if min > 0 && amount+amountLimitMoneyEpsilon < min {
		if mode == "intercept" {
			return 0, fmt.Errorf("低于最小金额 %.2f", min)
		}
		amount = roundMoney2(min)
	}
	return amount, nil
}

// convertMajorAmount 按货币表汇率经 USD 中转。同币种或汇率缺失时按 1:1。
func (a *App) convertMajorAmount(amount float64, from, to string) float64 {
	from = strings.ToUpper(strings.TrimSpace(from))
	to = strings.ToUpper(strings.TrimSpace(to))
	if from == "" || to == "" || from == to {
		return amount
	}
	usd := amount / a.currencyUSDRate(from)
	return usd * a.currencyUSDRate(to)
}

// currencyUSDRate 货币表约定：rate = 1 USD 可兑换的该币种数量；USD=1。
func (a *App) currencyUSDRate(code string) float64 {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" || code == "USD" {
		return 1
	}
	item, err := a.store.FindCurrencyByCode(code)
	if err != nil || item == nil || item.Rate <= 0 || math.IsNaN(item.Rate) || math.IsInf(item.Rate, 0) {
		return 1
	}
	return item.Rate
}

func roundMoney2(v float64) float64 {
	return math.Round(v*100) / 100
}
