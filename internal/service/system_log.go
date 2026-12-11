package service

import (
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"paymentcenter/internal/model"
	"paymentcenter/internal/store"
)

const systemLogBodyMaxRunes = 16000

var (
	redactLiveKey    = regexp.MustCompile(`sk_live_[A-Za-z0-9]+`)
	redactTestKey    = regexp.MustCompile(`sk_test_[A-Za-z0-9]+`)
	redactPubLiveKey = regexp.MustCompile(`pk_live_[A-Za-z0-9]+`)
	redactPubTestKey = regexp.MustCompile(`pk_test_[A-Za-z0-9]+`)
	redactWhsec      = regexp.MustCompile(`whsec_[A-Za-z0-9]+`)
	redactJSONSecret = regexp.MustCompile(`("(?:sk_secret|private_key|setup_token|wb_secret|access_token|signature|Api-Token|api-token)"\s*:\s*")([^"]*)(")`)
)

// SystemLogListItem 后台系统日志列表行。
type SystemLogListItem struct {
	ID        uint   `json:"id"`
	SiteBID   uint   `json:"siteBId"`
	Domain    string `json:"domain"`
	Action    string `json:"action"`
	OK        bool   `json:"ok"`
	Target    string `json:"target"`
	Request   string `json:"request"`
	Response  string `json:"response"`
	Message   string `json:"message"`
	CreatedBy string `json:"createdBy"`
	CreatedAt string `json:"createdAt"`
}

// SystemLogListQuery 系统日志筛选。
type SystemLogListQuery struct {
	Domain      string
	Kind        string
	Action      string
	OK          *bool
	CreatedFrom string
	CreatedTo   string
}

// ListSystemLogs 查询系统日志，最新在前。
func (a *App) ListSystemLogs(q SystemLogListQuery) ([]SystemLogListItem, error) {
	rows, err := a.store.ListSystemLogs(store.SystemLogListFilter{
		Domain:      strings.TrimSpace(q.Domain),
		Action:      strings.TrimSpace(q.Action),
		Actions:     model.SystemLogActionsByKind(strings.TrimSpace(q.Kind)),
		OK:          q.OK,
		CreatedFrom: strings.TrimSpace(q.CreatedFrom),
		CreatedTo:   strings.TrimSpace(q.CreatedTo),
	})
	if err != nil {
		return nil, err
	}
	out := make([]SystemLogListItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, SystemLogListItem{
			ID:        row.ID,
			SiteBID:   row.SiteBID,
			Domain:    row.Domain,
			Action:    row.Action,
			OK:        row.OK,
			Target:    row.Target,
			Request:   row.Request,
			Response:  row.Response,
			Message:   row.Message,
			CreatedBy: row.CreatedBy,
			CreatedAt: row.CreatedAt.Format("2006-01-02 15:04:05"),
		})
	}
	return out, nil
}

func (a *App) appendSiteBHTTPLog(siteB *model.SiteB, operator, action, target, request, response, message string, ok bool) {
	item := &model.SystemLog{
		Action:    action,
		OK:        ok,
		Target:    target,
		Request:   request,
		Response:  response,
		Message:   message,
		CreatedBy: operator,
	}
	if siteB != nil {
		item.SiteBID = siteB.ID
		item.Domain = siteB.Domain
	}
	a.appendSystemLog(item)
}

// AppendGatewayPayLog 记录 A 站 POST /api/gateway/pay 的原始请求和返回。
func (a *App) AppendGatewayPayLog(target string, payload []byte, contentType string, headers http.Header, respBody, message string, ok, hasAPIToken bool) {
	readable := FormatGatewayPayBodyForLog(contentType, payload)
	domain, orderNo := peekGatewayPayMeta([]byte(readable))
	if domain == "" && orderNo == "" {
		domain, orderNo = peekGatewayPayMeta(payload)
	}
	msg := strings.TrimSpace(message)
	if orderNo != "" {
		if msg == "" {
			msg = "订单 " + orderNo
		} else {
			msg = "订单 " + orderNo + "：" + msg
		}
	}
	if !hasAPIToken {
		if msg == "" {
			msg = "未带 Api-Token"
		} else {
			msg += "；未带 Api-Token"
		}
	}
	a.appendSystemLog(&model.SystemLog{
		Action:    model.SystemLogActionGatewayPay,
		OK:        ok,
		Domain:    domain,
		Target:    target,
		Request:   joinGatewayPayLogRequest(headers, readable),
		Response:  respBody,
		Message:   msg,
		CreatedBy: "gateway",
	})
}

func joinGatewayPayLogRequest(headers http.Header, body string) string {
	head := formatRequestHeadersForLog(headers)
	body = strings.TrimSpace(body)
	switch {
	case head != "" && body != "":
		return "headers:\n" + head + "\n\nbody:\n" + body
	case head != "":
		return "headers:\n" + head
	default:
		return body
	}
}

func formatRequestHeadersForLog(headers http.Header) string {
	if len(headers) == 0 {
		return ""
	}
	keys := make([]string, 0, len(headers))
	for key := range headers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, key := range keys {
		value := strings.Join(headers.Values(key), ", ")
		if isSecretRequestHeader(key) {
			if strings.TrimSpace(value) == "" {
				value = ""
			} else {
				value = "***"
			}
		}
		lines = append(lines, key+": "+value)
	}
	return strings.Join(lines, "\n")
}

func isSecretRequestHeader(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "api-token", "authorization", "cookie", "x-topwin-setup-token":
		return true
	default:
		return false
	}
}

func (a *App) appendSystemLog(item *model.SystemLog) {
	if a == nil || a.store == nil || item == nil {
		return
	}
	item.Action = strings.TrimSpace(item.Action)
	item.Target = clipRunes(item.Target, 512)
	item.Request = clipRunes(redactSecrets(item.Request), systemLogBodyMaxRunes)
	item.Response = clipRunes(redactSecrets(item.Response), systemLogBodyMaxRunes)
	item.Message = clipRunes(redactSecrets(item.Message), 512)
	item.CreatedBy = strings.TrimSpace(item.CreatedBy)
	item.CreatedAt = time.Now()
	_ = a.store.CreateSystemLog(item)
	cutoff := time.Now().AddDate(0, 0, -model.SystemLogRetentionDays)
	_ = a.store.DeleteSystemLogsBefore(cutoff)
}

func peekGatewayPayMeta(payload []byte) (domain, orderNo string) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(payload, &top); err != nil {
		return "", ""
	}
	domain = peekJSONString(top, "domain")
	orderNo = peekJSONString(top, "orderNumber")
	if raw, ok := top["order"]; ok && len(raw) > 0 {
		inner := raw
		if raw[0] == '"' {
			var asString string
			if err := json.Unmarshal(raw, &asString); err == nil && strings.TrimSpace(asString) != "" {
				inner = json.RawMessage(asString)
			}
		}
		var nested map[string]json.RawMessage
		if err := json.Unmarshal(inner, &nested); err == nil {
			if domain == "" {
				domain = peekJSONString(nested, "domain")
			}
			if orderNo == "" {
				orderNo = peekJSONString(nested, "orderNumber")
			}
		}
	}
	return domain, orderNo
}

func peekJSONString(obj map[string]json.RawMessage, key string) string {
	raw, ok := obj[key]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var asString string
	if err := json.Unmarshal(raw, &asString); err == nil {
		return strings.TrimSpace(asString)
	}
	return strings.Trim(strings.TrimSpace(string(raw)), `"`)
}

func redactSecrets(s string) string {
	s = redactLiveKey.ReplaceAllString(s, "sk_live_***")
	s = redactTestKey.ReplaceAllString(s, "sk_test_***")
	s = redactPubLiveKey.ReplaceAllString(s, "pk_live_***")
	s = redactPubTestKey.ReplaceAllString(s, "pk_test_***")
	s = redactWhsec.ReplaceAllString(s, "whsec_***")
	s = redactJSONSecret.ReplaceAllString(s, `${1}***${3}`)
	return s
}

func clipRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max]) + "..."
}
