# Drift 对接文档已迁移

> **本文档已迁移至 Drift 仓库，由 Drift 团队自行维护。**
>
> 新位置：`/data/drift/docs/VAULT-INTEGRATION.md`
>
> 迁移原因：本文档原由 DataGov 仓库代笔，但其中多处契约（端口、secret_ref 格式、
> 缓存策略、连接字段）与 Drift 实际源码冲突。为避免"代笔失真"，Drift 对接指南现由
> Drift 仓库基于自身源码维护。

## 在哪里找

- **Drift 落地指南**：`/data/drift/docs/VAULT-INTEGRATION.md`
- **跨项目契约（事实源）**：[CONTRACT.md](./CONTRACT.md)
- **mini-vault 契约**：`/data/CipherVault/INTEGRATION.md`

## DataGov 团队需要知道的（关于 Drift）

DataGov 只需保证向 Drift 注册连接时下发 `secret_ref`，不下发 `credential_source`：

```json
{
  "name": "datagov_ds-sample-postgresql",
  "db_type": "postgresql",
  "host": "10.40.64.101",
  "port": 5432,
  "database_name": "datagov_sample",
  "username": "postgres",
  "secret_ref": "vault:secret/data/datagov/ds-sample-postgresql#password",
  "credential_purpose": "migration"
}
```

详见 [CONTRACT.md](./CONTRACT.md) §6 与 [plan_datagov_vault_integration.md](./plan_datagov_vault_integration.md) §6.4。
