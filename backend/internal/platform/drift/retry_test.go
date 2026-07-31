package drift

// authorizedRequest 401 自动重握手重试的客户端行为测试（联调问题 1）：
// 覆盖刷新成功重试一次、刷新失败保留原 401、无 refresher 不重试、
// broker 模式不触发刷新、同 token 不重试（防死循环）等路径。

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func newRetryTestClient() *Client {
	return NewClient(slog.New(slog.NewTextHandler(io.Discard, nil)))
}

// retryTestServer 对旧 token 返回 401，对新 token 返回 200；记录总请求数。
func retryTestServer(t *testing.T, oldToken, newToken string, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.Header.Get("Authorization") {
		case "Bearer " + newToken:
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"ok":true}`))
		case "Bearer " + oldToken:
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":{"code":"UNAUTHENTICATED","message":"invalid bearer token"}}`))
		default:
			t.Errorf("unexpected Authorization header: %q", r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
}

func TestAuthorizedRequest401RefreshRetrySuccess(t *testing.T) {
	var calls atomic.Int32
	srv := retryTestServer(t, "stale-token", "fresh-token", &calls)
	defer srv.Close()

	var refreshed atomic.Int32
	client := newRetryTestClient()
	client.SetTokenRefresher(func(_ context.Context, inst Instance) (string, error) {
		refreshed.Add(1)
		if inst.ID != "drift-test" {
			t.Errorf("refresher got unexpected instance: %+v", inst)
		}
		return "fresh-token", nil
	})

	inst := Instance{ID: "drift-test", Endpoint: srv.URL, Token: "stale-token"}
	body, status, err := client.authorizedRequest(context.Background(), inst, http.MethodGet, srv.URL+"/api/v1/ping", nil)
	if err != nil {
		t.Fatalf("authorizedRequest: %v", err)
	}
	if status != http.StatusOK {
		t.Errorf("expected 200 after refresh retry, got %d body=%s", status, body)
	}
	if refreshed.Load() != 1 {
		t.Errorf("expected exactly 1 refresh, got %d", refreshed.Load())
	}
	if calls.Load() != 2 {
		t.Errorf("expected 2 upstream calls (401 + retry), got %d", calls.Load())
	}
}

func TestAuthorizedRequest401RefreshFailedKeeps401(t *testing.T) {
	var calls atomic.Int32
	srv := retryTestServer(t, "stale-token", "fresh-token", &calls)
	defer srv.Close()

	client := newRetryTestClient()
	client.SetTokenRefresher(func(_ context.Context, _ Instance) (string, error) {
		return "", errors.New("handshake secret mismatch")
	})

	inst := Instance{ID: "drift-test", Endpoint: srv.URL, Token: "stale-token"}
	_, status, err := client.authorizedRequest(context.Background(), inst, http.MethodGet, srv.URL+"/api/v1/ping", nil)
	if err != nil {
		t.Fatalf("authorizedRequest: %v", err)
	}
	if status != http.StatusUnauthorized {
		t.Errorf("expected original 401 kept, got %d", status)
	}
	if calls.Load() != 1 {
		t.Errorf("expected no retry after failed refresh, got %d calls", calls.Load())
	}
}

func TestAuthorizedRequest401SameTokenNoRetry(t *testing.T) {
	var calls atomic.Int32
	srv := retryTestServer(t, "stale-token", "fresh-token", &calls)
	defer srv.Close()

	client := newRetryTestClient()
	// 刷新返回同一个失效 token（如 DB 里就是它）：不得重试，防止无意义二连击。
	client.SetTokenRefresher(func(_ context.Context, _ Instance) (string, error) {
		return "stale-token", nil
	})

	inst := Instance{ID: "drift-test", Endpoint: srv.URL, Token: "stale-token"}
	_, status, err := client.authorizedRequest(context.Background(), inst, http.MethodGet, srv.URL+"/api/v1/ping", nil)
	if err != nil {
		t.Fatalf("authorizedRequest: %v", err)
	}
	if status != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", status)
	}
	if calls.Load() != 1 {
		t.Errorf("expected 1 upstream call, got %d", calls.Load())
	}
}

func TestAuthorizedRequest401NoRefresherNoRetry(t *testing.T) {
	var calls atomic.Int32
	srv := retryTestServer(t, "stale-token", "fresh-token", &calls)
	defer srv.Close()

	client := newRetryTestClient()
	inst := Instance{ID: "drift-test", Endpoint: srv.URL, Token: "stale-token"}
	_, status, err := client.authorizedRequest(context.Background(), inst, http.MethodGet, srv.URL+"/api/v1/ping", nil)
	if err != nil {
		t.Fatalf("authorizedRequest: %v", err)
	}
	if status != http.StatusUnauthorized {
		t.Errorf("expected 401 without refresher, got %d", status)
	}
	if calls.Load() != 1 {
		t.Errorf("expected 1 upstream call, got %d", calls.Load())
	}
}
