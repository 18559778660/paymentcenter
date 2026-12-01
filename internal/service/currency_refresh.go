package service

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"paymentcenter/internal/store"
)

// currencyRateAPIURL 免费美元中间价；rate = 1 USD 可兑换的该币种数量。
const currencyRateAPIURL = "https://open.er-api.com/v6/latest/USD"

var currencyRateHTTPClient = &http.Client{
	Timeout: 15 * time.Second,
}

type currencyRateAPIResponse struct {
	Result            string             `json:"result"`
	TimeLastUpdateUTC string             `json:"time_last_update_utc"`
	Rates             map[string]float64 `json:"rates"`
}

// CurrencyRateChange 单条汇率变化。
type CurrencyRateChange struct {
	Code string  `json:"code"`
	Name string  `json:"name"`
	From float64 `json:"from"`
	To   float64 `json:"to"`
}

// CurrencyRefreshResult 一键更新汇率的结果。
type CurrencyRefreshResult struct {
	Updated int                  `json:"updated"`
	Skipped int                  `json:"skipped"`
	Source  string               `json:"source"`
	AsOf    string               `json:"asOf"`
	Changes []CurrencyRateChange `json:"changes"`
}

// RefreshCurrencyRates 按美元中间价覆盖库里已有货币的汇率。USD 固定为 1；源里没有的币种跳过。
func (a *App) RefreshCurrencyRates(operator string) (*CurrencyRefreshResult, error) {
	payload, err := fetchUSDRates()
	if err != nil {
		return nil, err
	}
	list, err := a.store.ListCurrencies(store.CurrencyListFilter{})
	if err != nil {
		return nil, err
	}
	operator = strings.TrimSpace(operator)
	if operator == "" {
		operator = "system"
	}
	out := &CurrencyRefreshResult{
		Source:  "open.er-api.com",
		AsOf:    strings.TrimSpace(payload.TimeLastUpdateUTC),
		Changes: make([]CurrencyRateChange, 0, len(list)),
	}
	for i := range list {
		item := &list[i]
		code := strings.ToUpper(strings.TrimSpace(item.Code))
		next := 1.0
		if code != "USD" {
			rate, ok := payload.Rates[code]
			if !ok || rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
				out.Skipped++
				continue
			}
			next = roundCurrencyRate(rate)
		}
		from := roundCurrencyRate(item.Rate)
		if math.Abs(from-next) < 1e-8 {
			// 四位小数没变，只把库里多出来的尾差抹平，不当作汇率更新。
			if math.Abs(item.Rate-next) >= 1e-9 {
				item.Rate = next
				item.UpdatedBy = operator
				if err := a.store.SaveCurrency(item); err != nil {
					return nil, err
				}
			}
			continue
		}
		item.Rate = next
		item.UpdatedBy = operator
		if err := a.store.SaveCurrency(item); err != nil {
			return nil, err
		}
		out.Updated++
		out.Changes = append(out.Changes, CurrencyRateChange{
			Code: code,
			Name: item.Name,
			From: from,
			To:   next,
		})
	}
	return out, nil
}

func fetchUSDRates() (*currencyRateAPIResponse, error) {
	req, err := http.NewRequest(http.MethodGet, currencyRateAPIURL, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCurrencyRateFetchFail, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "paymentcenter-currency-refresh")
	resp, err := currencyRateHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCurrencyRateFetchFail, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCurrencyRateFetchFail, err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: HTTP %d", ErrCurrencyRateFetchFail, resp.StatusCode)
	}
	var payload currencyRateAPIResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCurrencyRateFetchFail, err)
	}
	if !strings.EqualFold(strings.TrimSpace(payload.Result), "success") || len(payload.Rates) == 0 {
		return nil, fmt.Errorf("%w: 汇率源返回无效", ErrCurrencyRateFetchFail)
	}
	return &payload, nil
}

// roundCurrencyRate 汇率保留 4 位小数，和编辑页一致。
func roundCurrencyRate(v float64) float64 {
	return math.Round(v*1e4) / 1e4
}
