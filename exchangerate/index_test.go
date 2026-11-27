package exchangerate

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// newTestServer 创建返回预设响应的测试服务器
func newTestServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	origURL, origClient, origSleep := upstreamURL, httpClient, retrySleep
	upstreamURL, httpClient, retrySleep = ts.URL, ts.Client(), func(time.Duration) {}
	t.Cleanup(func() {
		upstreamURL, httpClient, retrySleep = origURL, origClient, origSleep
	})
	return ts
}

const testAPIKey = apiKey

func TestFetchLatest_Unauthorized(t *testing.T) {

	var requests int
	newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		if got := r.Header.Get("Authorization"); got != "Bearer "+testAPIKey {
			t.Errorf("Authorization 头 = %q, 期望 Bearer key", got)
		}
		w.WriteHeader(http.StatusUnauthorized)
	})

	_, err := fetchLatest("USD", []string{"EUR", "GBP"})
	if err == nil {
		t.Fatal("401 时应返回错误")
	}
	if !strings.Contains(err.Error(), "missing or not valid") {
		t.Fatalf("401 错误信息应提示 key 缺失或无效，实际: %v", err)
	}
	if requests != 1 {
		t.Fatalf("401 时不应重试，请求数 = %d, 期望 1", requests)
	}
}

func TestFetchLatest_RateLimitedThenSuccess(t *testing.T) {
	var requests int
	newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		if requests == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"result": "success",
			"base": "USD",
			"market_session": "open",
			"timestamp": "2026-11-27T10:00:00Z",
			"rates": {"EUR": 0.9245, "GBP": 0.7891}
		}`))
	})

	rates, err := fetchLatest("USD", []string{"EUR", "GBP"})
	if err != nil {
		t.Fatalf("429 后按 Retry-After 重试应成功: %v", err)
	}
	if requests != 2 {
		t.Fatalf("请求数 = %d, 期望 2（一次限流 + 一次成功）", requests)
	}
	if rates.Rates["EUR"] != 0.9245 || rates.Rates["GBP"] != 0.7891 {
		t.Fatalf("汇率解析错误: %+v", rates.Rates)
	}
}

func TestFetchLatest_RateLimitedWaitTooLong(t *testing.T) {
	var requests int
	newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
	})

	_, err := fetchLatest("USD", []string{"EUR", "GBP"})
	if err == nil {
		t.Fatal("Retry-After 超过一分钟时应停止并返回错误")
	}
	if !strings.Contains(err.Error(), "exceeds the 60s limit") {
		t.Fatalf("错误信息应说明等待超限，实际: %v", err)
	}
	if requests != 1 {
		t.Fatalf("等待过长时不应重试，请求数 = %d, 期望 1", requests)
	}
}

func TestFetchLatest_RateLimitedExhaustsRetries(t *testing.T) {
	var requests int
	newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
	})

	_, err := fetchLatest("USD", []string{"EUR", "GBP"})
	if err == nil {
		t.Fatal("持续限流时应最终失败")
	}
	if !strings.Contains(err.Error(), "giving up after") {
		t.Fatalf("错误信息应说明重试后放弃，实际: %v", err)
	}
	if requests != maxRateLimitRetries+1 {
		t.Fatalf("请求数 = %d, 期望 %d（首次 + %d 次重试）", requests, maxRateLimitRetries+1, maxRateLimitRetries)
	}
}
