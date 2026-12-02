package service

import "time"

const homeChartDays = 7

// HomeOverview 首页成功订单统计，金额统一折成 USD。
type HomeOverview struct {
	SuccessOrderCount   int       `json:"successOrderCount"`
	SuccessAmount       float64   `json:"successAmount"`
	TodayOrderCount     int       `json:"todayOrderCount"`
	TodayAmount         float64   `json:"todayAmount"`
	YesterdayOrderCount int       `json:"yesterdayOrderCount"`
	YesterdayAmount     float64   `json:"yesterdayAmount"`
	MonthOrderCount     int       `json:"monthOrderCount"`
	MonthAmount         float64   `json:"monthAmount"`
	LastMonthOrderCount int       `json:"lastMonthOrderCount"`
	LastMonthAmount     float64   `json:"lastMonthAmount"`
	DailyLabels         []string  `json:"dailyLabels"`
	DailyOrderCounts    []int     `json:"dailyOrderCounts"`
	DailyAmounts        []float64 `json:"dailyAmounts"`
}

type homeBucket struct {
	count  int
	amount float64
}

func (b *homeBucket) add(usd float64) {
	b.count++
	b.amount = roundMoney2(b.amount + usd)
}

// GetHomeOverview 统计已支付订单：累计、今/昨、本月/上月、近 7 天。按北京时间切天。
func (a *App) GetHomeOverview() (HomeOverview, error) {
	rows, err := a.store.ListPaidOrdersForHome()
	if err != nil {
		return HomeOverview{}, err
	}

	nowBJ := time.Now().In(beijingLocation)
	todayStart := time.Date(nowBJ.Year(), nowBJ.Month(), nowBJ.Day(), 0, 0, 0, 0, beijingLocation)
	yesterdayStart := todayStart.Add(-24 * time.Hour)
	monthStart := time.Date(nowBJ.Year(), nowBJ.Month(), 1, 0, 0, 0, 0, beijingLocation)
	lastMonthStart := monthStart.AddDate(0, -1, 0)
	chartStart := todayStart.AddDate(0, 0, -(homeChartDays - 1))

	out := HomeOverview{
		DailyLabels:      make([]string, homeChartDays),
		DailyOrderCounts: make([]int, homeChartDays),
		DailyAmounts:     make([]float64, homeChartDays),
	}
	dayIndex := map[string]int{}
	for i := 0; i < homeChartDays; i++ {
		day := chartStart.AddDate(0, 0, i)
		label := day.Format("2006-01-02")
		out.DailyLabels[i] = label
		dayIndex[label] = i
	}

	var total, today, yesterday, month, lastMonth homeBucket
	for _, row := range rows {
		usd := roundMoney2(a.convertMajorAmount(
			stripeMinorToMajor(row.Amount, row.Currency),
			row.Currency,
			"USD",
		))
		paidAt := row.UpdatedAt.In(beijingLocation)
		total.add(usd)
		switch {
		case !paidAt.Before(todayStart):
			today.add(usd)
		case !paidAt.Before(yesterdayStart):
			yesterday.add(usd)
		}
		switch {
		case !paidAt.Before(monthStart):
			month.add(usd)
		case !paidAt.Before(lastMonthStart) && paidAt.Before(monthStart):
			lastMonth.add(usd)
		}
		if idx, ok := dayIndex[paidAt.Format("2006-01-02")]; ok {
			out.DailyOrderCounts[idx]++
			out.DailyAmounts[idx] = roundMoney2(out.DailyAmounts[idx] + usd)
		}
	}

	out.SuccessOrderCount = total.count
	out.SuccessAmount = total.amount
	out.TodayOrderCount = today.count
	out.TodayAmount = today.amount
	out.YesterdayOrderCount = yesterday.count
	out.YesterdayAmount = yesterday.amount
	out.MonthOrderCount = month.count
	out.MonthAmount = month.amount
	out.LastMonthOrderCount = lastMonth.count
	out.LastMonthAmount = lastMonth.amount
	return out, nil
}
