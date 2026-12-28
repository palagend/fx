// Package exchangerate 提供汇率查询服务端接口。
// 主数据源: Wise 汇率换算页面 (https://wise.com/gb/currency-converter/)
// 备用数据源: exchangerate.dev (https://exchangerate.dev/docs)
package exchangerate

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"api/utils"
)

const (
	// wiseBaseURL Wise 汇率换算页面基础地址（服务端抓取并解析，无 CORS 限制）
	wiseBaseURL = "https://wise.com/gb/currency-converter"
	// upstreamBaseURL exchangerate.dev API 基础地址（备用数据源）
	upstreamBaseURL = "https://api.exchangerate.dev"
	// maxRateLimitRetries 429 时最多重试次数
	maxRateLimitRetries = 3
	// maxRetryAfterSeconds Retry-After 超过该值则直接放弃
	maxRetryAfterSeconds = 60
	// apiKey exchangerate.dev API Key（项目方确认非敏感，直接内置）
	apiKey = "exr_live_4uEC1OycJbPB334JrYf6sNrOo7a-w85Ga234CTYz-NM"
	// wiseUserAgent 服务端抓取页面使用的浏览器 User-Agent
	wiseUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"
)

// RateResponse 统一返回给前端的汇率结构（附带数据源标识）
type RateResponse struct {
	Source    string  `json:"source"`    // 数据源: "wise" | "exchangerate.dev"
	Base      string  `json:"base"`      // 源货币
	Rate      float64 `json:"rate"`      // 汇率
	Timestamp int64   `json:"timestamp"` // 汇率时间（Unix 秒）
}

// wiseRateRegex 匹配页面内嵌 JSON 中的汇率字段:
// "rate":{"value":6.69466,"providerTimestamp":1798420320000,...}
var wiseRateRegex = regexp.MustCompile(`"rate":\{"value":([0-9.]+),"providerTimestamp":([0-9]+)`)

// fetchFromWise 抓取 Wise 汇率换算页面并解析汇率（主源，服务端无 CORS 限制）:
// GET {wiseURL}/{base-lower}-to-{target-lower}-rate?amount=1000
//
// 页面为 Next.js SSR 渲染，汇率以内嵌 JSON 形式存在于 HTML 中，
// 通过 wiseRateRegex 提取 value（汇率）与 providerTimestamp（毫秒时间戳）。
func fetchFromWise(base string, target string) (*RateResponse, error) {
	url := fmt.Sprintf("%s/%s-to-%s-rate?amount=1000", wiseURL, strings.ToLower(base), strings.ToLower(target))

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", wiseUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "en-GB,en;q=0.9")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, &APIError{
			Status:  resp.StatusCode,
			Message: "wise: unexpected status code",
		}
	}

	// 页面约 400-600KB，限制读取上限防止异常响应
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("读取 Wise 页面失败: %w", err)
	}

	m := wiseRateRegex.FindSubmatch(body)
	if m == nil {
		return nil, &APIError{
			Status:  http.StatusBadGateway,
			Message: "wise: rate data not found in page",
		}
	}

	rate, err := strconv.ParseFloat(string(m[1]), 64)
	if err != nil {
		return nil, &APIError{
			Status:  http.StatusBadGateway,
			Message: "wise: invalid rate value",
		}
	}

	tsMs, err := strconv.ParseInt(string(m[2]), 10, 64)
	if err != nil {
		tsMs = time.Now().UnixMilli()
	}

	return &RateResponse{
		Source:    "wise",
		Base:      base,
		Rate:      rate,
		Timestamp: tsMs / 1000,
	}, nil
}

// APIError 上游 API 错误
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("upstream API error (status %d): %s", e.Status, e.Message)
}

// 可注入项（便于测试）
var (
	// wiseURL 测试时可替换为 httptest 服务器
	wiseURL = wiseBaseURL
	// upstreamURL 测试时可替换为 httptest 服务器
	upstreamURL = upstreamBaseURL
	// httpClient 上游 HTTP 客户端
	httpClient = &http.Client{Timeout: 15 * time.Second}
	// retrySleep 测试时可替换为 no-op，避免真实等待
	retrySleep = time.Sleep
)

// exchangerateDevLatest exchangerate.dev /v1/latest 响应
type exchangerateDevLatest struct {
	Result        string             `json:"result"`
	Base          string             `json:"base"`
	MarketSession string             `json:"market_session"`
	Timestamp     string             `json:"timestamp"`
	DataUpdatedAt string             `json:"data_updated_at"`
	Rates         map[string]float64 `json:"rates"`
}

// fetchFromExchangerateDev 请求 exchangerate.dev 最新汇率（备用源）:
// GET {upstreamURL}/v1/latest/{base}?symbols=EUR
// Header: Authorization: Bearer <EXCHANGERATE_API_KEY>
//
// 错误处理:
//   - 缺少 API Key 或 401: 立即停止，不重试
//   - 429: 按 Retry-After 头等待后重试，最多 maxRateLimitRetries 次；
//     Retry-After 超过 60 秒则直接停止
func fetchFromExchangerateDev(base string, symbols []string) (*RateResponse, error) {
	url := fmt.Sprintf("%s/v1/latest/%s?symbols=%s", upstreamURL, base, strings.Join(symbols, ","))

	for attempt := 0; ; attempt++ {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+apiKey)
		req.Header.Set("Accept", "application/json")

		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, err
		}

		switch {
		case resp.StatusCode == http.StatusOK:
			defer resp.Body.Close()
			var rates exchangerateDevLatest
			if err := json.NewDecoder(resp.Body).Decode(&rates); err != nil {
				return nil, fmt.Errorf("解析汇率响应失败: %w", err)
			}
			// 逐个货币对转换为统一结构（本接口场景下 symbols 通常只有一个）
			for _, symbol := range symbols {
				if rate, ok := rates.Rates[symbol]; ok {
					ts, err := time.Parse(time.RFC3339, rates.Timestamp)
					if err != nil {
						ts = time.Now()
					}
					return &RateResponse{
						Source:    "exchangerate.dev",
						Base:      base,
						Rate:      rate,
						Timestamp: ts.Unix(),
					}, nil
				}
			}
			return nil, &APIError{
				Status:  http.StatusBadGateway,
				Message: "exchangerate.dev: rates for requested symbols not found",
			}

		case resp.StatusCode == http.StatusUnauthorized:
			// Key 缺失或无效，立即停止，不重试
			resp.Body.Close()
			return nil, &APIError{
				Status:  http.StatusUnauthorized,
				Message: "API key is missing or not valid",
			}

		case resp.StatusCode == http.StatusTooManyRequests:
			retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
			resp.Body.Close()

			// 等待超过一分钟，直接停止
			if retryAfter > maxRetryAfterSeconds {
				return nil, &APIError{
					Status:  http.StatusTooManyRequests,
					Message: fmt.Sprintf("rate limited, Retry-After %ds exceeds the %ds limit", retryAfter, maxRetryAfterSeconds),
				}
			}
			// 重试次数用尽
			if attempt >= maxRateLimitRetries {
				return nil, &APIError{
					Status:  http.StatusTooManyRequests,
					Message: fmt.Sprintf("rate limited, giving up after %d retries", maxRateLimitRetries),
				}
			}
			retrySleep(time.Duration(retryAfter) * time.Second)
			continue

		default:
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			resp.Body.Close()
			return nil, &APIError{
				Status:  resp.StatusCode,
				Message: fmt.Sprintf("unexpected response: %s", strings.TrimSpace(string(body))),
			}
		}
	}
}

// parseRetryAfter 解析 Retry-After 头（秒数）；无法解析时默认按 1 秒处理
func parseRetryAfter(header string) int {
	if header == "" {
		return 1
	}
	if seconds, err := strconv.Atoi(strings.TrimSpace(header)); err == nil && seconds >= 0 {
		return seconds
	}
	// HTTP-date 等格式：按 1 秒保守重试
	return 1
}

// Handler Vercel Go Serverless 入口
// GET /api/exchange-rate?base=USD&symbols=EUR
//
// 主源为 Wise 公开汇率端点（无需 Key）；失败时降级到 exchangerate.dev。
// 响应附带 source 字段标识实际使用的数据源。
func Handler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		utils.Error(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}

	base := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("base")))
	if base == "" {
		base = "USD"
	}
	if len(base) != 3 {
		utils.BadRequest(w, "无效的 base 货币代码")
		return
	}

	symbolsParam := r.URL.Query().Get("symbols")
	symbols := make([]string, 0)
	for _, s := range strings.Split(symbolsParam, ",") {
		s = strings.ToUpper(strings.TrimSpace(s))
		if s != "" {
			if len(s) != 3 {
				utils.BadRequest(w, fmt.Sprintf("无效的货币代码: %s", s))
				return
			}
			symbols = append(symbols, s)
		}
	}
	if len(symbols) == 0 {
		utils.BadRequest(w, "symbols 参数不能为空，例如 symbols=EUR,GBP")
		return
	}

	// 主源：Wise（支持单货币对，取第一个目标货币）
	var result *RateResponse
	var wiseErr, devErr error
	if len(symbols) == 1 {
		result, wiseErr = fetchFromWise(base, symbols[0])
	}

	// 备用源：exchangerate.dev（Wise 失败或请求了多个目标货币时）
	if result == nil {
		result, devErr = fetchFromExchangerateDev(base, symbols)
	}

	if result == nil {
		if wiseErr != nil {
			if apiErr, ok := wiseErr.(*APIError); ok {
				utils.Error(w, apiErr.Status, apiErr.Message)
				return
			}
		}
		if devErr != nil {
			if apiErr, ok := devErr.(*APIError); ok {
				utils.Error(w, apiErr.Status, apiErr.Message)
				return
			}
		}
		utils.InternalError(w, "获取汇率失败")
		return
	}

	utils.Success(w, result)
}
