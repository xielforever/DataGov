// Package vault 提供最小化 mini-vault (CipherVault) KV-v2 兼容 HTTP 客户端。
//
// 纯 net/http 实现，不引入 github.com/hashicorp/vault/api SDK。
// mini-vault 仅支持 KV-v2 读写 + 健康探活（见 docs/data_proxy/CONTRACT.md），
// 不支持 AppRole / Lease 续约 / 动态凭证 / Transit / mount 发现。
package vault

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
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
		},
		logger: logger,
	}
}

// HealthCheck 调用 GET /v1/sys/health（无需 token）。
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

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(body)))
	if err != nil {
		return "", err
	}
	req.Header.Set("X-Vault-Token", c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("vault write failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("vault write error %d: %s", resp.StatusCode, string(respBody))
	}

	secretRef := "vault:" + kvPath + "#password"
	c.logger.Info("secret written to vault", "dsID", dsID, "secret_ref", secretRef)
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("X-Vault-Token", c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("vault read failed: %w", err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return "", fmt.Errorf("secret not found in vault: %s", kvPath)
	case resp.StatusCode == http.StatusForbidden:
		return "", fmt.Errorf("vault access denied (check DATAGOV_VAULT_TOKEN)")
	case resp.StatusCode >= 400:
		respBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("vault read error %d: %s", resp.StatusCode, string(respBody))
	}

	var envelope struct {
		Data struct {
			Data     map[string]any `json:"data"`
			Metadata map[string]any `json:"metadata"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return "", fmt.Errorf("vault response decode failed: %w", err)
	}

	// 主路径: data.data.<field>（KV-v2，CONTRACT.md §1.4）
	if val, ok := envelope.Data.Data[field]; ok {
		return fmt.Sprintf("%v", val), nil
	}
	return "", fmt.Errorf("field %q not found in vault secret %s", field, kvPath)
}

// DeleteSecret 从 mini-vault 删除 secret。
// API: DELETE /v1/secret/data/datagov/{dsID}
func (c *Client) DeleteSecret(ctx context.Context, dsID string) error {
	kvPath := secretPathPrefix + dsID
	url := c.baseURL + "/v1/" + kvPath

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Vault-Token", c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("vault delete failed: %w", err)
	}
	defer resp.Body.Close()

	// 404 视为已删除，幂等成功。
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("vault delete error %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}
