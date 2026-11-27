// Package exchangerate 提供汇率查询服务端接口。
// 上游数据源: exchangerate.dev (https://exchangerate.dev/docs)
package exchangerate

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"api/utils"
)

const (
	// upstreamBaseURL exchangerate.dev API 基础地址
	upstreamBaseURL = "https://api.exchangerate.dev"
	// maxRateLimitRetries 429 时最多重试次数
	maxRateLimitRetries = 3
	// maxRetryAfterSeconds Retry-After 超过该值则直接放弃
	maxRetryAfterSeconds = 60
	// apiKey exchangerate.dev API Key（项目方确认非敏感，直接内置）
	apiKey = "exr_live_4uEC1OycJbPB334JrYf6sNrOo7a-w85Ga234CTYz-NM"
)

// 可注入项（便于测试）
var (
	// upstreamURL 测试时可替换为 httptest 服务器
	upstreamURL = upstreamBaseURL
	// httpClient 上游 HTTP 客户端
	httpClient = &http.Client{Timeout: 15 * time.Second}
	// retrySleep 测试时可替换为 no-op，避免真实等待
	retrySleep = time.Sleep
)

// APIError 上游 API 错误
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("exchangerate.dev API error (status %d): %s", e.Status, e.Message)
}

// LatestRates exchangerate.dev /v1/latest 响应
type LatestRates struct {
	Result        string             `json:"result"`
	Base          string             `json:"base"`
	MarketSession string             `json:"market_session"`
	Timestamp     string             `json:"timestamp"`
	DataUpdatedAt string             `json:"data_updated_at"`
	Rates         map[string]float64 `json:"rates"`
}

// fetchLatest 请求 exchangerate.dev 最新汇率:
// GET {upstreamURL}/v1/latest/{base}?symbols=EUR,GBP
// Header: Authorization: Bearer <EXCHANGERATE_API_KEY>
//
// 错误处理:
//   - 缺少 API Key 或 401: 立即停止，不重试
//   - 429: 按 Retry-After 头等待后重试，最多 maxRateLimitRetries 次；
//     Retry-After 超过 60 秒则直接停止
func fetchLatest(base string, symbols []string) (*LatestRates, error) {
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
			var rates LatestRates
			if err := json.NewDecoder(resp.Body).Decode(&rates); err != nil {
				return nil, fmt.Errorf("解析汇率响应失败: %w", err)
			}
			return &rates, nil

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
// GET /api/exchange-rate?base=USD&symbols=EUR,GBP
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

	rates, err := fetchLatest(base, symbols)
	if err != nil {
		if apiErr, ok := err.(*APIError); ok {
			utils.Error(w, apiErr.Status, apiErr.Message)
			return
		}
		utils.InternalError(w, "获取汇率失败")
		return
	}

	utils.Success(w, rates)
}
