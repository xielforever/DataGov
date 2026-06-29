// Package vault 提供最小化 mini-vault (CipherVault) KV-v2 兼容 HTTP 客户端。
//
// 纯 net/http 实现，不引入 github.com/hashicorp/vault/api SDK。
// mini-vault 仅支持 KV-v2 读写 + 健康探活（见 docs/data_proxy/CONTRACT.md），
// 不支持 AppRole / Lease 续约 / 动态凭证 / Transit / mount 发现。
package vault

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"

	"datagov/backend/internal/platform/tokenbroker"
)

// secretPathPrefix 是 DataGov 在 mini-vault 中的 KV-v2 路径前缀。
// 完整路径形如 secret/data/datagov/{dsID}。
const secretPathPrefix = "secret/data/datagov/"

// Client 是 mini-vault 的轻量 HTTP 客户端。
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
	logger     *slog.Logger
	broker     *tokenbroker.Broker // nil = 使用静态 token（向后兼容）
}

// NewClient 构造客户端。addr 形如 "http://127.0.0.1:8200"。
func NewClient(addr, token string, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	return &Client{
		baseURL: strings.TrimRight(addr, "/"),
		token:   token,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        10,
				MaxIdleConnsPerHost: 5,
				IdleConnTimeout:     30 * time.Second,
				DisableCompression:  false,
			},
		},
		logger: logger,
	}
}

// NewClientWithBroker 构造客户端并注入 Token Broker。
// broker 为 nil 时等价于 NewClient（使用静态 token）。
func NewClientWithBroker(addr, token string, logger *slog.Logger, broker *tokenbroker.Broker) *Client {
	c := NewClient(addr, token, logger)
	c.broker = broker
	return c
}

// resolveToken 返回本次请求应使用的 X-Vault-Token 值。
// 若 broker 已注入则通过 broker.Sign 生成动态 JWT，否则回退到静态 token。
func (c *Client) resolveToken(ctx context.Context, scope string) (string, error) {
	if c.broker != nil {
		jwt, _, err := c.broker.Sign(ctx, "vault", scope)
		if err != nil {
			return "", fmt.Errorf("tokenbroker sign failed: %w", err)
		}
		return jwt, nil
	}
	return c.token, nil
}

// retryableError 标记一个可重试的错误（超时、连接拒绝、5xx）。
type retryableError struct {
	err error
}

func (e *retryableError) Error() string { return e.err.Error() }
func (e *retryableError) Unwrap() error { return e.err }

// isRecoverableDoError 判断 httpClient.Do 返回的原始错误是否可重试。
// 仅重试超时和连接拒绝，不重试 DNS 错误、TLS 错误等。
func isRecoverableDoError(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}
	return false
}

// retryWithBackoff 以指数退避重试 fn，退避序列: 100ms → 200ms → 400ms。
// 仅当 fn 返回 *retryableError 时才重试；其他错误直接返回。
// maxRetries=3 表示最多 3 次重试（共 4 次尝试）。
func retryWithBackoff(ctx context.Context, maxRetries int, fn func() error) error {
	backoff := 100 * time.Millisecond
	var lastErr error

	for i := 0; i <= maxRetries; i++ {
		select {
		case <-ctx.Done():
			return fmt.Errorf("retry aborted: %w", ctx.Err())
		default:
		}

		err := fn()
		if err == nil {
			return nil
		}

		lastErr = err

		var re *retryableError
		if !errors.As(err, &re) {
			return err
		}

		if i == maxRetries {
			break
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("retry aborted: %w", ctx.Err())
		case <-time.After(backoff):
		}

		backoff *= 2
	}

	return fmt.Errorf("all %d retries exhausted: %w", maxRetries+1, lastErr)
}

// HealthCheck 调用 GET /v1/sys/health（无需 token，不重试）。
func (c *Client) HealthCheck(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v1/sys/health", nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("vault health check failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("vault unhealthy: status %d", resp.StatusCode)
	}
	return nil
}

// WriteSecret 把 {username,password} 写入 mini-vault KV-v2，返回 Drift 兼容的 secret_ref。
//
// API: POST /v1/secret/data/datagov/{dsID}
// 合并语义：payload 中未提供的字段保留旧值（见 CONTRACT.md §1.1）。
// 返回 secret_ref 格式: vault:secret/data/datagov/{dsID}#password
func (c *Client) WriteSecret(ctx context.Context, dsID, username, password string) (string, error) {
	kvPath := secretPathPrefix + dsID
	url := c.baseURL + "/v1/" + kvPath

	payload := map[string]any{
		"data": map[string]any{
			"password": password,
			"username": username,
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	token, err := c.resolveToken(ctx, "vault:secret:write")
	if err != nil {
		return "", err
	}

	var secretRef string
	err = retryWithBackoff(ctx, 3, func() error {
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(body)))
		if reqErr != nil {
			return reqErr
		}
		req.Header.Set("X-Vault-Token", token)
		req.Header.Set("Content-Type", "application/json")

		resp, doErr := c.httpClient.Do(req)
		if doErr != nil {
			if isRecoverableDoError(doErr) {
				return &retryableError{err: fmt.Errorf("vault write failed: %w", doErr)}
			}
			return fmt.Errorf("vault write failed: %w", doErr)
		}
		defer resp.Body.Close()

		if resp.StatusCode >= 400 {
			respBody, _ := io.ReadAll(resp.Body)
			msg := fmt.Errorf("vault write error %d: %s", resp.StatusCode, string(respBody))
			if resp.StatusCode >= 500 {
				return &retryableError{err: msg}
			}
			return msg
		}

		secretRef = "vault:" + kvPath + "#password"
		c.logger.Info("secret written to vault", "dsID", dsID, "secret_ref", secretRef)
		return nil
	})
	if err != nil {
		return "", err
	}
	return secretRef, nil
}

// ReadSecret 解析 secret_ref，返回字段值（通常为 password）。
//
// secret_ref 格式: vault:secret/data/datagov/{dsID}#password
// 取值顺序: data.data.<field> → 回退 data.<field>（与 Drift 一致，CONTRACT.md §1.4）
func (c *Client) ReadSecret(ctx context.Context, secretRef string) (string, error) {
	if !strings.HasPrefix(secretRef, "vault:") {
		return "", fmt.Errorf("invalid secret_ref prefix, expected 'vault:'")
	}

	ref := strings.TrimPrefix(secretRef, "vault:")
	hashIdx := strings.Index(ref, "#")
	if hashIdx == -1 {
		return "", fmt.Errorf("invalid secret_ref: missing #field fragment")
	}

	kvPath := ref[:hashIdx]
	field := ref[hashIdx+1:]

	url := c.baseURL + "/v1/" + kvPath

	token, tokenErr := c.resolveToken(ctx, "vault:secret:read")
	if tokenErr != nil {
		return "", tokenErr
	}

	var secretValue string
	err := retryWithBackoff(ctx, 3, func() error {
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if reqErr != nil {
			return reqErr
		}
		req.Header.Set("X-Vault-Token", token)

		resp, doErr := c.httpClient.Do(req)
		if doErr != nil {
			if isRecoverableDoError(doErr) {
				return &retryableError{err: fmt.Errorf("vault read failed: %w", doErr)}
			}
			return fmt.Errorf("vault read failed: %w", doErr)
		}
		defer resp.Body.Close()

		switch {
		case resp.StatusCode == http.StatusNotFound:
			return fmt.Errorf("secret not found in vault: %s", kvPath)
		case resp.StatusCode == http.StatusForbidden:
			return fmt.Errorf("vault access denied (check DATAGOV_VAULT_TOKEN)")
		case resp.StatusCode >= 400:
			respBody, _ := io.ReadAll(resp.Body)
			msg := fmt.Errorf("vault read error %d: %s", resp.StatusCode, string(respBody))
			if resp.StatusCode >= 500 {
				return &retryableError{err: msg}
			}
			return msg
		}

		var envelope struct {
			Data struct {
				Data     map[string]any `json:"data"`
				Metadata map[string]any `json:"metadata"`
			} `json:"data"`
		}
		if decErr := json.NewDecoder(resp.Body).Decode(&envelope); decErr != nil {
			return &retryableError{err: fmt.Errorf("vault response decode failed: %w", decErr)}
		}

		// 主路径: data.data.<field>（KV-v2，CONTRACT.md §1.4）
		if val, ok := envelope.Data.Data[field]; ok {
			secretValue = fmt.Sprintf("%v", val)
			return nil
		}
		return fmt.Errorf("field %q not found in vault secret %s", field, kvPath)
	})
	if err != nil {
		return "", err
	}
	return secretValue, nil
}

// DeleteSecret 从 mini-vault 删除 secret。
// API: DELETE /v1/secret/data/datagov/{dsID}
func (c *Client) DeleteSecret(ctx context.Context, dsID string) error {
	kvPath := secretPathPrefix + dsID
	url := c.baseURL + "/v1/" + kvPath

	token, err := c.resolveToken(ctx, "vault:secret:write")
	if err != nil {
		return err
	}

	return retryWithBackoff(ctx, 3, func() error {
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
		if reqErr != nil {
			return reqErr
		}
		req.Header.Set("X-Vault-Token", token)

		resp, doErr := c.httpClient.Do(req)
		if doErr != nil {
			if isRecoverableDoError(doErr) {
				return &retryableError{err: fmt.Errorf("vault delete failed: %w", doErr)}
			}
			return fmt.Errorf("vault delete failed: %w", doErr)
		}
		defer resp.Body.Close()

		// 404 视为已删除，幂等成功。
		if resp.StatusCode == http.StatusNotFound {
			return nil
		}
		if resp.StatusCode >= 400 {
			respBody, _ := io.ReadAll(resp.Body)
			msg := fmt.Errorf("vault delete error %d: %s", resp.StatusCode, string(respBody))
			if resp.StatusCode >= 500 {
				return &retryableError{err: msg}
			}
			return msg
		}
		return nil
	})
}
