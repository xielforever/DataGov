# E2E Test Specification: mini-vault 集成验证

> 端到端测试规约，验证 **DataGov**、**Drift** 与 **mini-vault (CipherVault)** 三者集成后的密钥流转、连通性测试和安全隔离。
> 基于 [CipherVault/HANDOFF.md](file:///D:/devops/CipherVault/HANDOFF.md)、[INTEGRATION.md](file:///D:/devops/CipherVault/INTEGRATION.md) 的实际契约编写。

---

## 1. 测试环境搭建

### 1.1 启动 mini-vault

使用 CipherVault 仓库的已编译二进制：

```powershell
# 终端 1: 启动 mini-vault
cd D:\devops\CipherVault
$env:MINI_VAULT_TOKENS = "x2era.com"
$env:MINI_VAULT_SEED = "seed.example.json"
.\mini-vault.exe
# 输出: listening on 127.0.0.1:8200
```

> 或使用 Docker Compose:
> ```powershell
> cd D:\devops\CipherVault
> $env:MINI_VAULT_TOKENS = "x2era.com"
> docker compose up --build
> ```

### 1.2 灌入 DataGov 数据源的测试凭证

```powershell
# 写入 DataGov 样例数据源的密码到 mini-vault
curl -s -X POST http://127.0.0.1:8200/v1/secret/data/datagov/ds-sample-postgresql `
  -H "X-Vault-Token: x2era.com" -H "Content-Type: application/json" `
  -d '{\"data\":{\"password\":\"实际PG密码\",\"username\":\"postgres\",\"host\":\"10.40.64.101\",\"port\":\"5432\",\"database\":\"datagov_sample\"}}'
```

### 1.3 环境变量配置

**DataGov `.env.local`** 新增：
```ini
DATAGOV_VAULT_ENABLED=true
DATAGOV_VAULT_ADDR=http://127.0.0.1:8200
DATAGOV_VAULT_TOKEN=x2era.com
```

**Drift 环境/配置**：
```bash
DRIFT_VAULT_ADDR=http://127.0.0.1:8200
DRIFT_VAULT_TOKEN=x2era.com
```
```yaml
secret_providers: [vault]
allow_plaintext_connection_passwords: false
```

### 1.4 自检 (先于所有测试)

运行 CipherVault 的 verify.sh 确认 mini-vault 契约就绪：

```powershell
$env:VAULT_ADDR = "http://127.0.0.1:8200"
$env:VAULT_TOKEN = "x2era.com"
bash D:/devops/CipherVault/scripts/verify.sh
```

期望输出：
```
== mini-vault / Drift contract verification ==
  health  GET /v1/sys/health -> 200                         [PASS]
  health  initialized=true sealed=false                     [PASS]
  read    GET /v1/secret/data/drift/conn1 (good token) -> 200 [PASS]
  read    body has data.data.password (Drift's parse path)  [PASS]
  auth    read with wrong token -> 403                      [PASS]
  nf      read missing path -> 404                          [PASS]
  guard   invalid-char path -> 400                          [PASS]
== result: 7 passed, 0 failed ==
```

> **全部 PASS 后再进行后续测试。** 如有 FAIL，先排查 mini-vault 侧问题。

### 1.5 获取 DataGov Bearer Token

后续 TC-02 / TC-03 / TC-05 的 DataGov API 调用都需要 `Authorization: Bearer <DATAGOV_TOKEN>`。
通过 DataGov 登录接口获取（管理员账号由 `DATAGOV_BOOTSTRAP_ADMIN_USERNAME` /
`DATAGOV_BOOTSTRAP_ADMIN_PASSWORD` 决定，默认 `admin`）：

```powershell
$login = curl -s -X POST http://127.0.0.1:8080/api/v1/auth/login `
  -H "Content-Type: application/json" `
  -d '{\"username\":\"admin\",\"password\":\"<你的管理员密码>\"}'
# 断言: HTTP 200, 返回体含 token 字段
$token = ($login | ConvertFrom-Json).token
$DATAGOV_TOKEN = "Bearer $token"   # 后续用 $DATAGOV_TOKEN 替换 <DATAGOV_TOKEN>
```

> 提示：登录返回的 token 形如 `datagov:dev:...`，有效期由
> `DATAGOV_AUTH_TOKEN_TTL_HOURS`（默认 8 小时）控制。E2E 执行前先跑这一步，
> 后续步骤复用同一个 `$DATAGOV_TOKEN`。

---

## 2. E2E 测试用例

### TC-01: mini-vault 基础设施就绪 (P0)

| 项目 | 说明 |
|---|---|
| **目的** | 确认 mini-vault 服务可达、认证有效 |
| **前置** | mini-vault 运行中 |

**步骤与断言**：

```powershell
# (a) 健康探活 (无需 Token)
$health = curl -s -w "`n%{http_code}" http://127.0.0.1:8200/v1/sys/health
# 断言: HTTP 200
# 断言: body 含 "initialized":true, "sealed":false

# (b) 有效 Token 读取
$read = curl -s -w "`n%{http_code}" -H "X-Vault-Token: x2era.com" `
  http://127.0.0.1:8200/v1/secret/data/drift/conn1
# 断言: HTTP 200
# 断言: body.data.data.password 存在且非空

# (c) 无效 Token 拒绝
$authFail = curl -s -w "`n%{http_code}" -H "X-Vault-Token: wrong-token" `
  http://127.0.0.1:8200/v1/secret/data/drift/conn1
# 断言: HTTP 403
```

---

### TC-02: DataGov 凭证写入 Vault (P0)

| 项目 | 说明 |
|---|---|
| **目的** | 确认 DataGov 创建数据源时密码写入 mini-vault，DB 中不存明文 |
| **前置** | DataGov 后端启动且 `DATAGOV_VAULT_ENABLED=true` |

**步骤**：
1. 调用 DataGov API 创建测试数据源：
   ```powershell
   $resp = curl -s -X POST http://127.0.0.1:8080/api/v1/metadata/data-sources `
     -H "Content-Type: application/json" -H "Authorization: Bearer <DATAGOV_TOKEN>" `
     -d '{\"name\":\"e2e_vault_test\",\"type\":\"PostgreSQL\",\"host\":\"10.40.64.101\",\"port\":5432,\"database\":\"datagov_sample\",\"username\":\"postgres\",\"password\":\"test_password_123\",\"env\":\"测试\"}'
   ```
2. 提取返回的 `id` (如 `ds-xxx`)

**断言**：

| 检查点 | 验证方式 | 预期 |
|---|---|---|
| DataGov DB 无明文 | `SELECT password_ciphertext, credential_type, secret_ref FROM data_source_credentials WHERE data_source_id='ds-xxx'` | `password_ciphertext IS NULL`, `credential_type='vault'`, `secret_ref='vault:secret/data/datagov/ds-xxx#password'` |
| mini-vault 已写入 | `curl -H "X-Vault-Token: x2era.com" http://127.0.0.1:8200/v1/secret/data/datagov/ds-xxx` | 200, `data.data.password = "test_password_123"` |

---

### TC-03: DataGov 凭证读取 (直连兜底密码解析) (P0)

| 项目 | 说明 |
|---|---|
| **目的** | 确认 DataGov 能通过 `secret_ref` 从 mini-vault 动态读取密码 |
| **前置** | TC-02 通过 |

**步骤**：
1. 关闭 Drift 服务（或将数据源设为 `direct_only`）
2. 调用测试连接 API：
   ```powershell
   curl -s -X POST http://127.0.0.1:8080/api/v1/metadata/data-sources/ds-xxx/test `
     -H "Authorization: Bearer <DATAGOV_TOKEN>"
   ```

**断言**：
- 返回 `status: "success"` 或 `status: "online"`
- 返回消息含 `本地直连`（表明走了 DataGov 直连通道而非 Drift）
- DataGov 后端日志显示：从 vault 读取凭证成功

---

### TC-04: Drift 通过 secret_ref 解析密码 (P0)

| 项目 | 说明 |
|---|---|
| **目的** | 确认 Drift 能正确解析 `secret_ref` 并连接目标数据库 |
| **前置** | Drift 运行中，`secret_providers:[vault]` 已配置 |

**步骤**：
1. 确保 DataGov 为该数据源注册了 Drift 连接，且连接配置中包含 `secret_ref`
2. 通过 DataGov 触发测试连接（路由走 Drift）

**断言**：
- 返回 `status: "ok"` 或 `"online"`，消息含 `via Drift`
- Drift 日志显示：secret_ref 解析成功
- Drift 依赖状态确认：
  ```powershell
  curl -s http://localhost:8082/api/v1/system/dependencies
  # vault 依赖 status=UP
  ```

---

### TC-05: DataGov → Drift 全通道测试连接 (P1)

| 项目 | 说明 |
|---|---|
| **目的** | 验证 DataGov 注册 Drift 连接时传递 `credential_source=vault` + `secret_ref` |
| **前置** | TC-02 通过，Drift 运行中 |

**步骤**：
1. DataGov 创建数据源（或使用已有的 `ds-sample-postgresql`）
2. 检查 Drift 连接详情

**断言**：
- Drift 连接中 `credential_source = "vault"`
- Drift 连接中 `secret_ref = "vault:secret/data/datagov/ds-sample-postgresql#password"`
- Drift 连接中 `password` 字段为空或不存在
- 测试连接成功

---

### TC-06: 密码轮转自动生效 (P1)

| 项目 | 说明 |
|---|---|
| **目的** | 验证在 mini-vault 中更新密码后，DataGov 和 Drift 无需重启即可使用新密码 |
| **前置** | TC-04 或 TC-05 通过 |

**步骤**：
1. 在目标数据库中修改测试账号密码为 `new_password_456`
2. 在 mini-vault 中更新对应 secret（合并语义，只更新 password）：
   ```powershell
   curl -s -X POST http://127.0.0.1:8200/v1/secret/data/datagov/ds-sample-postgresql `
     -H "X-Vault-Token: x2era.com" -H "Content-Type: application/json" `
     -d '{\"data\":{\"password\":\"new_password_456\"}}'
   ```
3. 等待缓存过期（≤5 分钟，或立即重试测试连接触发刷新）
4. 测试连接

**断言**：
- 测试连接成功（使用新密码）
- 未重启 DataGov 或 Drift 进程
- mini-vault 中 `metadata.version` 递增（合并写入自动 +1）

---

### TC-07: 安全边界 — 非法路径防御 (P2)

| 项目 | 说明 |
|---|---|
| **目的** | 验证 mini-vault 的路径安全校验 |
| **前置** | mini-vault 运行中 |

**步骤与断言**：

```powershell
# (a) 路径遍历攻击
curl -s -w "`n%{http_code}" --path-as-is `
  -H "X-Vault-Token: x2era.com" `
  "http://127.0.0.1:8200/v1/secret/data/datagov/../drift/conn1"
# 断言: HTTP 400 (路径含 ..)

# (b) 非法字符
curl -s -w "`n%{http_code}" `
  -H "X-Vault-Token: x2era.com" `
  "http://127.0.0.1:8200/v1/secret/data/datagov/bad%20name"
# 断言: HTTP 400 (路径含空格)

# (c) 不存在的 path
curl -s -w "`n%{http_code}" `
  -H "X-Vault-Token: x2era.com" `
  "http://127.0.0.1:8200/v1/secret/data/datagov/__nonexistent__"
# 断言: HTTP 404

# (d) 首尾斜杠
curl -s -w "`n%{http_code}" `
  -H "X-Vault-Token: x2era.com" `
  "http://127.0.0.1:8200/v1/secret/data//datagov/test/"
# 断言: HTTP 400
```

---

### TC-08: Token 轮换 (P2)

| 项目 | 说明 |
|---|---|
| **目的** | 验证 Token 轮换流程不中断服务 |
| **前置** | 所有服务运行中 |

**步骤**：
1. 停止 mini-vault
2. 修改 `MINI_VAULT_TOKENS` 为新值（如 `openssl rand -hex 32` 生成）
3. 重启 mini-vault
4. 同步更新 DataGov 的 `DATAGOV_VAULT_TOKEN` 和 Drift 的 `DRIFT_VAULT_TOKEN`
5. 重启 DataGov 和 Drift
6. 测试连接

**断言**：
- 使用旧 Token 读取返回 403
- 使用新 Token 读取正常
- 测试连接成功

---

## 3. 自动化验证脚本 (PowerShell)

```powershell
#!/usr/bin/env pwsh
# e2e-vault-verify.ps1 — DataGov + mini-vault 集成快速验证
$ErrorActionPreference = "Stop"
$VaultAddr = "http://127.0.0.1:8200"
$VaultToken = "x2era.com"
$DataGovAddr = "http://127.0.0.1:8080"
$pass = 0; $fail = 0

function Assert($name, $condition) {
    if ($condition) { Write-Host "  [PASS] $name" -ForegroundColor Green; $script:pass++ }
    else { Write-Host "  [FAIL] $name" -ForegroundColor Red; $script:fail++ }
}

Write-Host "`n== E2E: mini-vault integration verification ==`n"

# 1. Health
$h = Invoke-WebRequest -Uri "$VaultAddr/v1/sys/health" -UseBasicParsing -ErrorAction SilentlyContinue
Assert "mini-vault health -> 200" ($h.StatusCode -eq 200)
Assert "initialized=true" ($h.Content -match '"initialized":true')

# 2. Read with valid token
$r = Invoke-WebRequest -Uri "$VaultAddr/v1/secret/data/drift/conn1" `
  -Headers @{"X-Vault-Token"=$VaultToken} -UseBasicParsing
Assert "read drift/conn1 -> 200" ($r.StatusCode -eq 200)
$json = $r.Content | ConvertFrom-Json
Assert "data.data.password exists" ($null -ne $json.data.data.password)

# 3. Auth rejection
try {
    Invoke-WebRequest -Uri "$VaultAddr/v1/secret/data/drift/conn1" `
      -Headers @{"X-Vault-Token"="wrong"} -UseBasicParsing -ErrorAction Stop
    Assert "wrong token -> 403" $false
} catch {
    Assert "wrong token -> 403" ($_.Exception.Response.StatusCode.value__ -eq 403)
}

# 4. 404 for missing path
try {
    Invoke-WebRequest -Uri "$VaultAddr/v1/secret/data/datagov/__missing__" `
      -Headers @{"X-Vault-Token"=$VaultToken} -UseBasicParsing -ErrorAction Stop
    Assert "missing path -> 404" $false
} catch {
    Assert "missing path -> 404" ($_.Exception.Response.StatusCode.value__ -eq 404)
}

# 5. Write DataGov test secret
$writeBody = '{"data":{"password":"e2e_test_pw","username":"e2e_user"}}'
$w = Invoke-WebRequest -Uri "$VaultAddr/v1/secret/data/datagov/e2e-test-ds" `
  -Method POST -Headers @{"X-Vault-Token"=$VaultToken; "Content-Type"="application/json"} `
  -Body $writeBody -UseBasicParsing
Assert "write datagov secret -> 200/204" ($w.StatusCode -lt 300)

# 6. Read back
$rb = Invoke-WebRequest -Uri "$VaultAddr/v1/secret/data/datagov/e2e-test-ds" `
  -Headers @{"X-Vault-Token"=$VaultToken} -UseBasicParsing
$rbJson = $rb.Content | ConvertFrom-Json
Assert "read back password matches" ($rbJson.data.data.password -eq "e2e_test_pw")

# 7. Cleanup
Invoke-WebRequest -Uri "$VaultAddr/v1/secret/data/datagov/e2e-test-ds" `
  -Method DELETE -Headers @{"X-Vault-Token"=$VaultToken} -UseBasicParsing | Out-Null
Assert "delete test secret -> success" $true

Write-Host "`n== result: $pass passed, $fail failed ==`n"
if ($fail -gt 0) { exit 1 }
```

---

## 4. 测试环境拓扑

```mermaid
graph LR
    subgraph "开发环境 (同一台机器)"
        MV["mini-vault<br/>:8200"]
        DG["DataGov 后端<br/>:8080"]
        DR["Drift 代理<br/>:8082"]
        FE["DataGov 前端<br/>:5174"]
        PG["PostgreSQL<br/>:5432"]
    end

    FE -->|API| DG
    DG -->|"X-Vault-Token<br/>写入/读取 secret"| MV
    DG -->|"注册连接<br/>secret_ref"| DR
    DR -->|"X-Vault-Token<br/>读取 secret"| MV
    DG -.->|"直连兜底<br/>(Drift 不可用时)"| PG
    DR -->|"代理通道"| PG
```
