package service

// normalizeChannelSettleRate 结算比例限制在 0-100。0 表示未配置，按 100% 结算。
func normalizeChannelSettleRate(rate int) int {
	if rate < 0 {
		return 0
	}
	if rate > 100 {
		return 100
	}
	return rate
}

// calcSettleAmount 按通道结算比例计算应结金额（最小货币单位）。
// 不改用户付款、也不改发给 B / Stripe 的金额；0 或 100 都按原金额结算。
func calcSettleAmount(amountMinor int64, rate int) int64 {
	if amountMinor <= 0 {
		return 0
	}
	rate = normalizeChannelSettleRate(rate)
	if rate <= 0 || rate >= 100 {
		return amountMinor
	}
	return (amountMinor*int64(rate) + 50) / 100
}
