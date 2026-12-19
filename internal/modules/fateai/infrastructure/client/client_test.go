package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	fateaicontract "github.com/dujiao-next/internal/modules/fateai/contract"
)

func TestHTTPClientDoesNotSendOriginAndParsesStructuredErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			t.Errorf("Origin header must not be sent, got %q", r.Header.Get("Origin"))
		}
		if r.Header.Get("Authorization") != "Bearer fk_test_secret" {
			t.Errorf("unexpected authorization header: %q", r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/orders":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Request-Id", "req-price-1")
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"code":"price_changed","detail":"价格已变动","unitPriceFen":9500}`))
		case "/redeem/submit":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", "42")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"code":"rate_limited","detail":"too many requests"}`))
		case "/account":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("CF-Ray", "8abc12345678-SJC")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`<!DOCTYPE html><html><title>Just a moment...</title></html>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewHTTPClient(5 * time.Second)
	c.SetRateLimitPerMin(6000)

	_, err := c.CreateOrder(context.Background(), srv.URL, "fk_test_secret", fateaicontract.CreateOrderRequest{
		ProductID:            "persona-single",
		Quantity:             1,
		ExpectedUnitPriceFen: 8000,
		IdempotencyKey:       "order-test-0001",
	})
	var apiErr *fateaicontract.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %v", err)
	}
	if apiErr.Code != "price_changed" || apiErr.UnitPriceFen == nil || *apiErr.UnitPriceFen != 9500 || apiErr.RequestID != "req-price-1" {
		t.Fatalf("unexpected price_changed error: %+v", apiErr)
	}

	_, err = c.SubmitRedeem(context.Background(), srv.URL, "fk_test_secret", fateaicontract.RedeemSubmitRequest{
		CardCode:       "PER-ABCD-EFGH-JKLM",
		Account:        "user@example.com",
		Link:           "https://verify.example.com/test",
		IdempotencyKey: "redeem-test-0001",
	})
	apiErr = nil
	if !errors.As(err, &apiErr) || apiErr.Code != "rate_limited" || apiErr.RetryAfterSec != 42 {
		t.Fatalf("unexpected rate_limited error: %+v (%v)", apiErr, err)
	}

	_, err = c.GetAccount(context.Background(), srv.URL, "fk_test_secret")
	apiErr = nil
	if !errors.As(err, &apiErr) || !apiErr.IsCloudflare || apiErr.CFRay != "8abc12345678-SJC" {
		t.Fatalf("expected cloudflare error, got %+v (%v)", apiErr, err)
	}
}
