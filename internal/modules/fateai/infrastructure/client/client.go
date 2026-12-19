package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	fateaicontract "github.com/dujiao-next/internal/modules/fateai/contract"
	fateaidomain "github.com/dujiao-next/internal/modules/fateai/domain"
)

const (
	defaultHTTPTimeout = 20 * time.Second
	maxResponseBytes   = 2 << 20 // 2MB
	userAgentValue     = "dujiao-next-fateai/1.0"
)

// HTTPClient 实现 FateAI 服务端 API 调用，内置限流节拍、无 Origin 头、Cloudflare 拦截识别与脱敏错误处理。
type HTTPClient struct {
	httpClient *http.Client

	rateMu        sync.Mutex
	rateLimitPM   int
	lastRequestAt time.Time
}

var _ fateaicontract.Client = (*HTTPClient)(nil)

func NewHTTPClient(timeout time.Duration) *HTTPClient {
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}
	return &HTTPClient{
		httpClient: &http.Client{
			Timeout: timeout,
		},
		rateLimitPM: fateaidomain.DefaultRateLimitPerMin,
	}
}

func (c *HTTPClient) SetRateLimitPerMin(limit int) {
	if limit <= 0 {
		return
	}
	c.rateMu.Lock()
	c.rateLimitPM = limit
	c.rateMu.Unlock()
}

func (c *HTTPClient) waitForRateLimit(ctx context.Context) error {
	c.rateMu.Lock()
	limit := c.rateLimitPM
	if limit <= 0 {
		limit = fateaidomain.DefaultRateLimitPerMin
	}
	// 留 10% 余量避免逼近账户总限速
	effective := float64(limit) * 0.9
	if effective < 1 {
		effective = 1
	}
	minInterval := time.Duration(float64(time.Minute) / effective)
	wait := time.Until(c.lastRequestAt.Add(minInterval))
	if wait <= 0 {
		c.lastRequestAt = time.Now()
		c.rateMu.Unlock()
		return nil
	}
	c.lastRequestAt = c.lastRequestAt.Add(minInterval)
	c.rateMu.Unlock()

	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *HTTPClient) GetAccount(ctx context.Context, baseURL, apiKey string) (*fateaicontract.AccountResponse, error) {
	var out fateaicontract.AccountResponse
	if err := c.doJSON(ctx, http.MethodGet, baseURL, "/account", apiKey, nil, &out); err != nil {
		return nil, err
	}
	if out.API.RateLimitPerMin > 0 {
		c.SetRateLimitPerMin(out.API.RateLimitPerMin)
	}
	return &out, nil
}

func (c *HTTPClient) ListProducts(ctx context.Context, baseURL, apiKey string) (*fateaicontract.ProductsResponse, error) {
	var out fateaicontract.ProductsResponse
	if err := c.doJSON(ctx, http.MethodGet, baseURL, "/products", apiKey, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *HTTPClient) CreateOrder(ctx context.Context, baseURL, apiKey string, req fateaicontract.CreateOrderRequest) (*fateaicontract.CreateOrderResponse, error) {
	var out fateaicontract.CreateOrderResponse
	if err := c.doJSON(ctx, http.MethodPost, baseURL, "/orders", apiKey, req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *HTTPClient) GetOrder(ctx context.Context, baseURL, apiKey, orderNo string) (*fateaicontract.GetOrderResponse, error) {
	var out fateaicontract.GetOrderResponse
	path := "/orders/" + url.PathEscape(strings.TrimSpace(orderNo))
	if err := c.doJSON(ctx, http.MethodGet, baseURL, path, apiKey, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *HTTPClient) SubmitRedeem(ctx context.Context, baseURL, apiKey string, req fateaicontract.RedeemSubmitRequest) (*fateaicontract.RedeemSubmitResponse, error) {
	var out fateaicontract.RedeemSubmitResponse
	if err := c.doJSON(ctx, http.MethodPost, baseURL, "/redeem/submit", apiKey, req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *HTTPClient) GetRedeem(ctx context.Context, baseURL, apiKey, cardCode string) (*fateaicontract.GetRedeemResponse, error) {
	var out fateaicontract.GetRedeemResponse
	path := "/redeem/" + url.PathEscape(strings.TrimSpace(cardCode))
	if err := c.doJSON(ctx, http.MethodGet, baseURL, path, apiKey, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *HTTPClient) ListRedeems(ctx context.Context, baseURL, apiKey, updatedSince string, limit int) (*fateaicontract.ListRedeemResponse, error) {
	params := url.Values{}
	params.Set("updatedSince", strings.TrimSpace(updatedSince))
	if limit > 0 {
		if limit > 200 {
			limit = 200
		}
		params.Set("limit", strconv.Itoa(limit))
	}
	path := "/redeem?" + params.Encode()
	var out fateaicontract.ListRedeemResponse
	if err := c.doJSON(ctx, http.MethodGet, baseURL, path, apiKey, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *HTTPClient) doJSON(ctx context.Context, method, baseURL, path, apiKey string, payload interface{}, out interface{}) error {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return fateaicontract.ErrNotConfigured
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = fateaidomain.DefaultBaseURL
	}

	if err := c.waitForRateLimit(ctx); err != nil {
		return err
	}

	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("marshal fateai request: %w", err)
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, bodyReader)
	if err != nil {
		return fmt.Errorf("build fateai request: %w", err)
	}
	// 防封规则：禁止发送 Origin，由服务端使用 Bearer Key 调用
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgentValue)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("fateai http request failed: %w", err)
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("read fateai response: %w", err)
	}

	contentType := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type")))
	cfRay := strings.TrimSpace(resp.Header.Get("CF-Ray"))
	requestID := strings.TrimSpace(resp.Header.Get("X-Request-Id"))
	retryAfter := parseRetryAfterSeconds(resp.Header.Get("Retry-After"))

	if isCloudflareChallenge(resp.StatusCode, contentType, cfRay, rawBody) {
		return &fateaicontract.APIError{
			StatusCode:   resp.StatusCode,
			Code:         "cloudflare_blocked",
			Detail:       "received cloudflare challenge or block response",
			CFRay:        cfRay,
			RequestID:    requestID,
			IsCloudflare: true,
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &fateaicontract.APIError{
			StatusCode:    resp.StatusCode,
			RetryAfterSec: retryAfter,
			RequestID:     requestID,
			CFRay:         cfRay,
		}
		parseAPIErrorBody(rawBody, apiErr)
		return apiErr
	}

	if out != nil && len(rawBody) > 0 {
		if err := json.Unmarshal(rawBody, out); err != nil {
			return fmt.Errorf("decode fateai response: %w", err)
		}
	}
	return nil
}

type rawAPIErrorPayload struct {
	Detail        string                 `json:"detail"`
	Code          string                 `json:"code"`
	Fields        map[string]interface{} `json:"fields"`
	UnitPriceFen  *int64                 `json:"unitPriceFen"`
	BalanceFen    *int64                 `json:"balanceFen"`
	ShortfallFen  *int64                 `json:"shortfallFen"`
	RequiredScope string                 `json:"requiredScope"`
	LimitFen      *int64                 `json:"limitFen"`
	SpentFen      *int64                 `json:"spentFen"`
}

func parseAPIErrorBody(body []byte, target *fateaicontract.APIError) {
	if len(body) == 0 || target == nil {
		return
	}
	var parsed rawAPIErrorPayload
	if err := json.Unmarshal(body, &parsed); err == nil && (parsed.Code != "" || parsed.Detail != "") {
		target.Code = strings.TrimSpace(parsed.Code)
		target.Detail = strings.TrimSpace(parsed.Detail)
		target.Fields = parsed.Fields
		target.UnitPriceFen = parsed.UnitPriceFen
		target.BalanceFen = parsed.BalanceFen
		target.ShortfallFen = parsed.ShortfallFen
		target.RequiredScope = strings.TrimSpace(parsed.RequiredScope)
		target.LimitFen = parsed.LimitFen
		target.SpentFen = parsed.SpentFen
		return
	}
	target.Code = fmt.Sprintf("http_%d", target.StatusCode)
	text := strings.TrimSpace(string(body))
	if len(text) > 256 {
		text = text[:256]
	}
	target.Detail = text
}

func parseRetryAfterSeconds(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0
	}
	if sec, err := strconv.Atoi(trimmed); err == nil && sec > 0 {
		return sec
	}
	if t, err := http.ParseTime(trimmed); err == nil {
		delta := int(time.Until(t).Seconds())
		if delta > 0 {
			return delta
		}
	}
	return 0
}

func isCloudflareChallenge(statusCode int, contentType, cfRay string, body []byte) bool {
	if strings.Contains(contentType, "application/json") {
		return false
	}
	lower := strings.ToLower(string(body))
	isHTML := strings.Contains(contentType, "text/html") || strings.Contains(lower, "<html") || strings.Contains(lower, "<!doctype html")
	if !isHTML {
		return false
	}
	if cfRay != "" && (statusCode == http.StatusForbidden || statusCode == http.StatusServiceUnavailable || statusCode == http.StatusTooManyRequests) {
		return true
	}
	return strings.Contains(lower, "just a moment") ||
		strings.Contains(lower, "cf-browser-verification") ||
		strings.Contains(lower, "attention required! | cloudflare") ||
		strings.Contains(lower, "/cdn-cgi/challenge-platform")
}
