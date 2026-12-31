package service

import (
	"sort"
	"strings"
	"time"
)

const homeChartDays = 7

// HomeCountryStat 首页成功订单的国家分布。
type HomeCountryStat struct {
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	OrderCount int     `json:"orderCount"`
	Amount     float64 `json:"amount"`
}

// HomeOverview 首页成功订单统计，金额统一折成 USD。
type HomeOverview struct {
	SuccessOrderCount   int               `json:"successOrderCount"`
	SuccessAmount       float64           `json:"successAmount"`
	TodayOrderCount     int               `json:"todayOrderCount"`
	TodayAmount         float64           `json:"todayAmount"`
	YesterdayOrderCount int               `json:"yesterdayOrderCount"`
	YesterdayAmount     float64           `json:"yesterdayAmount"`
	MonthOrderCount     int               `json:"monthOrderCount"`
	MonthAmount         float64           `json:"monthAmount"`
	LastMonthOrderCount int               `json:"lastMonthOrderCount"`
	LastMonthAmount     float64           `json:"lastMonthAmount"`
	DailyLabels         []string          `json:"dailyLabels"`
	DailyOrderCounts    []int             `json:"dailyOrderCounts"`
	DailyAmounts        []float64         `json:"dailyAmounts"`
	CountryStats        []HomeCountryStat `json:"countryStats"`
}

type homeBucket struct {
	count  int
	amount float64
}

func (b *homeBucket) add(usd float64) {
	b.count++
	b.amount = roundMoney2(b.amount + usd)
}

func homeOrderCountry(shipCountry, billCountry string) string {
	code := strings.ToUpper(strings.TrimSpace(shipCountry))
	if code == "" {
		code = strings.ToUpper(strings.TrimSpace(billCountry))
	}
	return code
}

func homeCountryName(code string) string {
	if code == "" {
		return "未填写"
	}
	if name, ok := countryNameByCode(code); ok {
		return name
	}
	return code
}

// GetHomeOverview 统计已支付订单：累计、今/昨、本月/上月、近 7 天、国家分布。按北京时间切天。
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
		CountryStats:     []HomeCountryStat{},
	}
	countryBuckets := map[string]*homeBucket{}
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
		code := homeOrderCountry(row.ShipCountry, row.BillCountry)
		bucket := countryBuckets[code]
		if bucket == nil {
			bucket = &homeBucket{}
			countryBuckets[code] = bucket
		}
		bucket.add(usd)
	}

	for code, bucket := range countryBuckets {
		out.CountryStats = append(out.CountryStats, HomeCountryStat{
			Code:       code,
			Name:       homeCountryName(code),
			OrderCount: bucket.count,
			Amount:     bucket.amount,
		})
	}
	sort.Slice(out.CountryStats, func(i, j int) bool {
		if out.CountryStats[i].OrderCount != out.CountryStats[j].OrderCount {
			return out.CountryStats[i].OrderCount > out.CountryStats[j].OrderCount
		}
		if out.CountryStats[i].Amount != out.CountryStats[j].Amount {
			return out.CountryStats[i].Amount > out.CountryStats[j].Amount
		}
		return out.CountryStats[i].Code < out.CountryStats[j].Code
	})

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
