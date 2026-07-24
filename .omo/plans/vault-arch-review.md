# vault-arch-review - Work Plan

## TL;DR (For humans)

Review whether Vault usage in two Drift connection scenarios is architecturally rational, using six principles: Single Source of Truth, Least Privilege, Auditability, Fault Isolation, Rotation Consistency, Defense in Depth.

## Scope

Evaluate Scenario A (DataGov proxy → Vault → Drift reads via secret_ref) and Scenario B (Drift standalone → local encrypted storage, zero Vault) against six architectural principles. Identify blocking production issues and make prioritized recommendations.

## Todos

- [ ] 1. **Six-principle evaluation of Scenario A (DataGov proxy registration with Vault)**
     What to evaluate: DataGov writes password to Vault, stores only secret_ref, Drift resolves via secret_ref. Vault is SSOT. Issues: SPOF (no HA), static shared token, secret_ref plaintext in DB, no read cache.
     Principles: SSOT(✅), LeastPrivilege(⚠️ static token), Auditability(⚠️ Drift reads not logged), FaultIsolation(❌ Vault down = all dead), Rotation(✅ single write point), Defense(⚠️ single layer).
     References: docs/data_proxy/CONTRACT.md, docs/data_proxy/plan_datagov_vault_integration.md, .omo/plans/drift-vault-hardening.md
     Acceptance: Verdict per principle + overall RATIONAL/NEEDS_IMPROVEMENT/IRRATIONAL

- [ ] 2. **Six-principle evaluation of Scenario B (Drift standalone, bypass Vault)**
     What to evaluate: Drift creates connection with plaintext password, encrypts locally, never touches Vault. Issues: credential dual-write, rotation inconsistency, audit blind spot, leakage surface per instance.
     Principles: SSOT(❌ dual copies), LeastPrivilege(⚠️ per-instance copies), Auditability(❌ invisible to DataGov), FaultIsolation(✅ self-contained), Rotation(❌ stale local copies), Defense(⚠️ env-key only).
     References: internal/runner/writer.go, internal/metadata/connection_repo.go
     Acceptance: Verdict per principle + overall RATIONAL/NEEDS_IMPROVEMENT/IRRATIONAL

- [ ] 3. **Identify blocking production issues across both scenarios**
     Must list concrete issues with severity (P0/P1/P2). Minimum: Vault SPOF (P0), static token (P0), credential dual-write (P0).
     Acceptance: Prioritized list of blocking issues

- [ ] 4. **Produce prioritized recommendations**
     Concrete, actionable recommendations ordered by priority. Include: Vault read cache, Token Broker, credential_source enforcement, secret_ref encryption.
     Acceptance: Prioritized recommendation list with rationale

## Commit strategy

No commits - this is an analysis plan for review purposes only.
