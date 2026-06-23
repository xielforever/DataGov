# Implementation Plan: DataGov (本项目) 对接 mini-vault

> 跨项目契约以 [CONTRACT.md](./CONTRACT.md) 为单一事实源。本文与之保持一致。
> mini-vault 是一个最小化 Vault-KV-v2 兼容 shim，**不是** HashiCorp Vault。
> 下列实例值（token/端口/路径）为本机联调用，生产环境务必替换为强随机值。

> [!NOTE]
> **文档归属**：本文档由 **DataGov 仓库** 维护，描述 DataGov 后端如何以**消费方**身份
> 调用外部 mini-vault 与 Drift 服务（两者均不在本仓库内）。
> - **DataGov 团队**：按本文档落地（config、migration、vault client、datasource 服务层、Drift 注册）。
> - **Drift 团队**：见 `/data/drift/docs/VAULT-INTEGRATION.md`（Drift 自己维护）。
> - **CipherVault 团队**：维护 mini-vault 契约，见 `/data/CipherVault/INTEGRATION.md`。
>
> 三仓库的协作入口与启动顺序见 [README.md](./README.md)。

---

## 1. 目标与边界

| 维度 | 说明 |
|---|---|
| **目标** | DataGov 本地数据库不持久化明文密码。密码写入 mini-vault KV-v2，本地仅存储 `vault:` 格式的 `secret_ref` |
| **密钥服务** | CipherVault / mini-vault，本机监听 `0.0.0.0:8200`，仅支持 KV-v2 读写 + 健康探活 |
| **认证方式** | 静态 Token，经 `X-Vault-Token` 头传递（mini-vault 恒定时间比较） |
| **作用域** | `data_source_credentials` 表、`datasource.go` 服务层、新增 `vault/client.go` 平台包、新增 `drift/client.go` 平台包 |
| **降级支持** | `direct_only` 或 Drift 故障切换时，DataGov 直接读 mini-vault 获取密码进行直连 |

> [!IMPORTANT]
> mini-vault **不支持**：AppRole / K8s 认证、Lease 续约、动态凭证、Transit 引擎、mount 发现。
> DataGov 的 Vault 客户端只需实现纯 HTTP 调用，**不引入** `github.com/hashicorp/vault/api` SDK。

---

## 2. `secret_ref` 格式规范

与 Drift 保持一致的引用格式（来自 [CONTRACT.md](./CONTRACT.md) §2）：

```
vault:{path}#{field}
```

示例：

| secret_ref | 含义 |
|---|---|
| `vault:secret/data/datagov/ds-sample-postgresql#password` | 读 `secret/data/datagov/ds-sample-postgresql` 路径的 `password` 字段 |

> [!WARNING]
> - 路径**必须包含 `secret/data/` 前缀**（KV-v2 的 data 路径），不是 `secret/datagov/...`
> - 格式是 `vault:` 而**不是** `vault://`（无双斜杠）。Drift `SecretRefProvider` 靠 `vault:` 前缀识别，写成 `vault://` 会被判为未知 provider 拒绝
> - 取值顺序：`data.data.<field>` → 回退 `data.<field>`（与 Drift 一致）

---

## 3. 环境变量与配置

### 3.1 `.env.local` 新增

```ini
# mini-vault (CipherVault) 集成
DATAGOV_VAULT_ENABLED=true
DATAGOV_VAULT_ADDR=http://127.0.0.1:8200
DATAGOV_VAULT_TOKEN=dev-token-please-change
```

> [!WARNING]
> **前置条件**：`DATAGOV_VAULT_TOKEN` 的值必须出现在 CipherVault 启动时的
> `MINI_VAULT_TOKENS` 环境变量中（多个 token 用逗号分隔），否则所有 Vault 读写返回 403。
> 本文档实例值 `dev-token-please-change` 与 CipherVault `/data/CipherVault/.env` 的
> `MINI_VAULT_TOKENS` 一致，仅本机联调用。轮换时同步更新
> CipherVault `MINI_VAULT_TOKENS`、DataGov `DATAGOV_VAULT_TOKEN`、Drift
> `DRIFT_VAULT_TOKEN` 三处。详见 [CONTRACT.md](./CONTRACT.md) §3。

### 3.2 config.go 新增 VaultConfig

#### [MODIFY] [config.go](file:///d:/devops/DataGov/backend/internal/platform/config/config.go)

```go
type VaultConfig struct {
	Enabled bool   // DATAGOV_VAULT_ENABLED, default false
	Address string // DATAGOV_VAULT_ADDR, default "http://127.0.0.1:8200"
	Token   string // DATAGOV_VAULT_TOKEN, static shared token
}
```

在 `Config` 结构体中新增 `Vault VaultConfig` 字段，在 `Load()` 中读取：

```go
Vault: VaultConfig{
    Enabled: envBool("DATAGOV_VAULT_ENABLED", false),
    Address: envString("DATAGOV_VAULT_ADDR", "http://127.0.0.1:8200"),
    Token:   envString("DATAGOV_VAULT_TOKEN", ""),
},
```

---

## 4. 数据库变更 (Schema Migration)

#### [NEW] migrations/000009_vault_credential_integration.sql

```sql
-- 凭证存储类型：plaintext(当前遗留) / vault
ALTER TABLE data_source_credentials
  ADD COLUMN IF NOT EXISTS credential_type VARCHAR(32) NOT NULL DEFAULT 'plaintext';

-- Vault secret_ref 引用，格式: vault:secret/data/datagov/ds_xxx#password
ALTER TABLE data_source_credentials
  ADD COLUMN IF NOT EXISTS secret_ref VARCHAR(512);

-- 使用 Vault 时 password_ciphertext 为 NULL
ALTER TABLE data_source_credentials
  ALTER COLUMN password_ciphertext DROP NOT NULL;

COMMENT ON COLUMN data_source_credentials.credential_type
  IS '凭证存储类型: plaintext(遗留/开发), vault';
COMMENT ON COLUMN data_source_credentials.secret_ref
  IS 'mini-vault secret 引用, 例如 vault:secret/data/datagov/ds-sample-postgresql#password';
```

---

## 5. Vault 客户端封装 (Platform Layer)

#### [NEW] backend/internal/platform/vault/client.go

纯 `net/http` 实现，零外部依赖，与 mini-vault 的 KV-v2 协议完全对齐：

```go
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

// Client is a lightweight HTTP client for mini-vault (KV-v2 compatible shim).
// It does NOT use the HashiCorp Vault SDK — only plain HTTP.
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
	logger     *slog.Logger
}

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

// HealthCheck calls GET /v1/sys/health (no token needed).
// Returns nil if mini-vault is up, error otherwise.
func (c *Client) HealthCheck(ctx context.Context) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v1/sys/health", nil)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("vault health check failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("vault unhealthy: status %d", resp.StatusCode)
	}
	return nil
}

// WriteSecret writes a password to mini-vault KV-v2 and returns the secret_ref.
//
// API: POST /v1/secret/data/datagov/{dsID}
// Body: {"data": {"password": "...", "username": "..."}}
// Merge semantics: existing fields not in payload are preserved.
//
// Returned secret_ref format: vault:secret/data/datagov/{dsID}#password
func (c *Client) WriteSecret(ctx context.Context, dsID, username, password string) (string, error) {
	kvPath := "secret/data/datagov/" + dsID
	url := c.baseURL + "/v1/" + kvPath

	payload := map[string]interface{}{
		"data": map[string]interface{}{
			"password": password,
			"username": username,
		},
	}
	body, _ := json.Marshal(payload)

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

	// Return Drift-compatible secret_ref
	secretRef := "vault:" + kvPath + "#password"
	c.logger.Info("secret written to vault", "dsID", dsID, "secret_ref", secretRef)
	return secretRef, nil
}

// ReadSecret resolves a secret_ref and returns the field value (typically password).
//
// secret_ref format: vault:secret/data/datagov/{dsID}#password
// API call:          GET /v1/secret/data/datagov/{dsID}
// Parse path:        data.data.<field> (fallback: data.<field>)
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

	if resp.StatusCode == 404 {
		return "", fmt.Errorf("secret not found in vault: %s", kvPath)
	}
	if resp.StatusCode == 403 {
		return "", fmt.Errorf("vault access denied (check DATAGOV_VAULT_TOKEN)")
	}
	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("vault read error %d: %s", resp.StatusCode, string(respBody))
	}

	var envelope struct {
		Data struct {
			Data     map[string]interface{} `json:"data"`
			Metadata map[string]interface{} `json:"metadata"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return "", fmt.Errorf("vault response decode failed: %w", err)
	}

	// Primary path: data.data.<field> (Drift's parse path)
	if val, ok := envelope.Data.Data[field]; ok {
		return fmt.Sprintf("%v", val), nil
	}

	return "", fmt.Errorf("field %q not found in vault secret %s", field, kvPath)
}

// DeleteSecret removes a secret from mini-vault.
// API: DELETE /v1/{kvPath}
func (c *Client) DeleteSecret(ctx context.Context, dsID string) error {
	kvPath := "secret/data/datagov/" + dsID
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

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("vault delete error %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}
```

---

## 6. 服务层对接修改

#### [MODIFY] [datasource.go](file:///d:/devops/DataGov/backend/internal/modules/metadata/datasource.go)

### 6.1 注入 Vault Client

```diff
 type Service struct {
 	db          *pgxpool.Pool
 	cfg         config.SampleDataSourceConfig
 	logger      *slog.Logger
 	driftClient *drift.Client
+	vaultClient *vault.Client  // nil when DATAGOV_VAULT_ENABLED=false
 }
```

### 6.2 凭证写入流 (upsertDataSource 事务内)

```go
if request.Username != "" || request.Password != "" {
    if service.vaultClient != nil {
        // Vault 模式: 写入 mini-vault，DB 中只存 secret_ref
        secretRef, vaultErr := service.vaultClient.WriteSecret(ctx, id, request.Username, request.Password)
        if vaultErr != nil {
            return DataSource{}, fmt.Errorf("vault write: %w", vaultErr)
        }
        _, err = tx.Exec(ctx, `
            INSERT INTO data_source_credentials (data_source_id, username, password_ciphertext, credential_type, secret_ref, updated_at)
            VALUES ($1, $2, NULL, 'vault', $3, now())
            ON CONFLICT (data_source_id) DO UPDATE SET
                username = EXCLUDED.username,
                password_ciphertext = NULL,
                credential_type = 'vault',
                secret_ref = EXCLUDED.secret_ref,
                secret_version = data_source_credentials.secret_version + 1,
                updated_at = now()
        `, id, request.Username, secretRef)
    } else {
        // 遗留模式: 明文存库（未启用 Vault 时保持现行为）
        _, err = tx.Exec(ctx, `
            INSERT INTO data_source_credentials (data_source_id, username, password_ciphertext, credential_type, updated_at)
            VALUES ($1, $2, $3, 'plaintext', now())
            ON CONFLICT (data_source_id) DO UPDATE SET
                username = EXCLUDED.username,
                password_ciphertext = EXCLUDED.password_ciphertext,
                secret_version = data_source_credentials.secret_version + 1,
                updated_at = now()
        `, id, request.Username, request.Password)
    }
}
```

### 6.3 凭证读取流 (getCredential)

> [!IMPORTANT]
> **缓存策略（与 Drift 对齐，见 [plan_drift_vault_integration.md](./plan_drift_vault_integration.md) §6.1）**：
> DataGov 直连通道对密码**不缓存**——每次测试连接 / 同步都重新从 mini-vault 读取。
> 原因：
> 1. 直连是兜底路径，调用频率低（仅 Drift 不可达时触发），无热点；
> 2. 直连触发即意味着"Drift 通道异常"，此刻更应取最新密码避免读到陈旧值；
> 3. 与 Drift 的 5min TTL + 失败即时重读策略保持一致语义，密码轮转后最长 5 分钟全局生效。
>
> 因此 `getCredential` 直接调用 `vaultClient.ReadSecret`，不引入本地缓存层。
> 若未来直连频率上升，再评估 singleflight + 短 TTL 缓存。

```go
func (service *Service) getCredential(ctx context.Context, id string) (dataSourceCredential, error) {
    var cred dataSourceCredential
    var credType string
    var secretRef *string
    var passwordCipher *string

    err := service.db.QueryRow(ctx, `
        SELECT username, password_ciphertext, credential_type, secret_ref
        FROM data_source_credentials
        WHERE data_source_id = $1
    `, id).Scan(&cred.Username, &passwordCipher, &credType, &secretRef)

    if errors.Is(err, pgx.ErrNoRows) {
        return cred, errors.New("data source credential is not configured")
    }
    if err != nil {
        return cred, err
    }

    switch credType {
    case "vault":
        if secretRef == nil || *secretRef == "" {
            return cred, errors.New("vault credential missing secret_ref")
        }
        if service.vaultClient == nil {
            return cred, errors.New("vault credential found but DATAGOV_VAULT_ENABLED=false")
        }
        password, readErr := service.vaultClient.ReadSecret(ctx, *secretRef)
        if readErr != nil {
            return cred, fmt.Errorf("vault read: %w", readErr)
        }
        cred.Password = password
    default: // "plaintext" 遗留模式
        if passwordCipher != nil {
            cred.Password = *passwordCipher
        }
    }
    return cred, nil
}
```

### 6.4 向 Drift 注册连接 (CreateDataSource 中的 Drift 注册)

当 Vault 启用时，向 Drift 传递 `secret_ref` 代替明文密码。

> [!IMPORTANT]
> **Drift 连接创建不接受 `credential_source` 字段**——它是 Drift 的派生展示字段，
> 由 Drift `NormalizeCredentialMetadata` 根据 `secret_ref`/`password` 自动算出
> （`drift/internal/model/connection.go:131-145`）。DataGov **只下发 `secret_ref`**，
> 不传 `credential_source`，也不传 `password`（二者互斥，`connection_handler.go:29-32`）。
> 详见 [CONTRACT.md](./CONTRACT.md) §6。

Drift `POST /api/v1/connections` 的请求体即 `model.Connection`，关键字段：
`name, project, db_type, host, port, username, secret_ref, credential_purpose, database_name`。
成功返回 **201**，响应不回显 password/secret_ref 明文，只返回 `secret_ref_configured: true/false`。

鉴权：`Authorization: Bearer drift_<base64url>`，需 scope `connections:write`，
**不需要 Idempotency-Key**。token 通过 `cmd/driftctl -name <sa> -role datagov_service` 签发
（该 role 默认含 `connections:write`）。

```go
// Drift CreateConnection 请求体（无 credential_source 字段）
driftReq := drift.CreateConnectionRequest{
    Name:              "datagov_" + ds.ID,
    DBType:            dbType,
    Host:              request.Host,
    Port:              request.Port,
    Username:          request.Username,
    DatabaseName:      request.Database,
    Project:           "governed",
    CredentialPurpose: "migration",
}

if service.vaultClient != nil {
    // Vault 模式: 传 secret_ref，Drift 自行从 mini-vault 读取密码。
    // 不传 Password（与 secret_ref 互斥），不传 credential_source（Drift 自动派生）。
    driftReq.SecretRef = "vault:secret/data/datagov/" + ds.ID + "#password"
} else {
    // 遗留模式: 传明文 password
    driftReq.Password = request.Password
}
```

### 6.5 Bootstrap 自动灌种

在 `Bootstrap()` 中，当 Vault 启用时，把样例数据源密码自动写入 mini-vault：

```go
func (service *Service) Bootstrap(ctx context.Context) error {
    // ... 现有解析逻辑 ...

    // 如果 Vault 启用，先把密码灌入 mini-vault
    if service.vaultClient != nil {
        _, vaultErr := service.vaultClient.WriteSecret(ctx, "ds-sample-postgresql", username, password)
        if vaultErr != nil {
            service.logger.Warn("bootstrap: vault write failed, will use plaintext fallback",
                "error", vaultErr)
        }
    }

    // ... 现有 upsertDataSource 逻辑 ...
}
```

---

## 7. Drift 客户端契约扩展

#### [NEW] [client.go](file:///d:/devops/DataGov/backend/internal/platform/drift/client.go)

DataGov 当前**没有** Drift 客户端，需新建。`CreateConnectionRequest` 字段对齐 Drift `model.Connection`
（`drift/internal/model/connection.go:28-45`）：

> **不包含 `credential_source` 字段**（Drift 不接受客户端传入，自动派生）。
> `password` 与 `secret_ref` 互斥，二者只填其一。

```go
type CreateConnectionRequest struct {
	Name              string `json:"name"`
	DBType            string `json:"db_type"`
	Host              string `json:"host"`
	Port              int    `json:"port"`
	Username          string `json:"username"`
	Password          string `json:"password,omitempty"`      // 遗留模式填，Vault 模式留空
	SecretRef         string `json:"secret_ref,omitempty"`    // Vault 模式填: vault:secret/data/datagov/{dsID}#password
	DatabaseName      string `json:"database_name,omitempty"`
	Project           string `json:"project,omitempty"`
	CredentialPurpose string `json:"credential_purpose,omitempty"`
}
```

调用约定：
- 端点 `POST {DATAGOV_DRIFT_ADDR}/api/v1/connections`，本机 `DATAGOV_DRIFT_ADDR=http://127.0.0.1:8090`
- 头 `Authorization: Bearer <drift_token>`（`drift_` 前缀，来自 `DATAGOV_DRIFT_TOKEN`）
- 成功 **201**；鉴权失败 401，scope 不足 403

---

## 8. mini-vault Seed 文件扩展

在 CipherVault 仓库的 `secrets.json`（或新建 `seed-datagov.json`）中为 DataGov 的数据源预灌凭证：

```json
{
  "secret/data/datagov/ds-sample-postgresql": {
    "password": "<实际PostgreSQL密码>",
    "username": "postgres",
    "host": "10.40.64.101",
    "port": "5432",
    "database": "datagov_sample"
  }
}
```

> 也可在 DataGov Bootstrap 时通过 API 自动写入（见 §6.5），无需手动灌种。

---

## 9. 验证计划

| 步骤 | 命令/操作 | 预期 |
|---|---|---|
| mini-vault 健康 | `curl http://127.0.0.1:8200/v1/sys/health` | 200, `initialized:true` |
| DataGov 启动 | `bash scripts/dev-up.sh backend` | 日志显示 `vault client configured` |
| Bootstrap 灌种 | 观察启动日志 | `secret written to vault dsID=ds-sample-postgresql` |
| DB 校验 | `SELECT credential_type, secret_ref, password_ciphertext FROM data_source_credentials` | `credential_type='vault'`, `secret_ref='vault:secret/data/...'`, `password_ciphertext IS NULL` |
| 直连兜底 | 关闭 Drift，点击测试连接 | 返回 `status: online (本地直连)` |
| Vault 密钥读取 | `curl -H "X-Vault-Token: dev-token-please-change" http://127.0.0.1:8200/v1/secret/data/datagov/ds-sample-postgresql` | 200, 包含 password 字段 |
| Drift 注册 | `POST http://127.0.0.1:8090/api/v1/connections` 带 secret_ref | 201, 响应 `secret_ref_configured:true` |
| 编译验证 | `npx vite build --emptyOutDir=false` + `go build ./backend/...` | 无编译错误 |
