---
slug: func-verification-round1
status: drafting
intent: clear
pending-action: write .omo/plans/func-verification-round1.md
approach: <fill: the approach you intend to plan>
---

# Draft: func-verification-round1

## Components (topology ledger)

<!-- id | outcome (one line) | status: active|deferred | evidence path -->

C1 | Backend Go API (datagov-api on :8091) — all existing routes must return correct data | active | .omo/evidence/task-_-func-verification-round1.txt
C2 | PostgreSQL 127.0.0.1:5432 — datagov_sample DB accessible for sync + catalog | active | .omo/evidence/task-1-func-verification-round1.txt
C3 | Drift server 127.0.0.1:8082 — handshake + registration must work | active | .omo/evidence/task-12-func-verification-round1.txt
C4 | mini-vault 127.0.0.1:8200 — credential write/read must work | active | .omo/evidence/task-8-func-verification-round1.txt
C5 | React+Vite frontend :5174 — all pages render, handle errors gracefully | active | .omo/evidence/task-5-6-7-18-func-verification-round1.png
C6 | Task backend stub (new) — 13 tables, 23 routes, seed data | active | .omo/evidence/task-3-4-func-verification-round1.txt
C7 | Playwright E2E (new) — 2 spec files covering happy + error | active | tests/e2e/func-verification-_.spec.mjs
C8 | MySQL 127.0.0.1:3306 (optional) — skip if unavailable | deferred | .omo/evidence/task-9-func-verification-round1.txt
C9 | ClickHouse (unregistrable) — verify type appears in supported list, do NOT create instance | deferred | .omo/evidence/task-9-func-verification-round1.txt

## Open assumptions (announced defaults)

<!-- assumption | adopted default | rationale | reversible? -->

1. Task backend is stub-only (no scheduler, no executor) | Minimal migration + route handlers returning JSON | User confirmed: "作业开发仅前端渲染验证，模拟数据仅限未实现的功能" | Yes — can add real backend later
2. Drift endpoint 8090 → 8082 | Fix in .env.local | Actual Drift server runs on 8082 per systemctl + health check | Yes — config change only
3. MySQL is optional | Skip if port 3306 not found | 10.0.0.1 is unreachable; check localhost only | Yes — can add MySQL later
4. Lineage edges won't auto-populate from sync | Document expected behavior, verify empty state handles gracefully | Sync populates asset_tables + asset_columns only; edges are a separate concern | Yes
5. ClickHouse creation blocked by backend | Verify type in supported-types list only | Registrable:false in drift/types.go | No — backend change needed for registration
6. Task pages error-state bug is documented, not fixed | Document in todo 6, no code change to TaskSchedule.tsx | Task module is stub — fixing bugs would be production dev, not verification | Yes

## Findings (cited - path:lines)

F1. Backend routes: 67 handlers in server.go:78-204. Data source CRUD, Drift CRUD+provision, Script CRUD+run+publish+versions exist. NO task/workflow routes. Cited: backend/internal/platform/server/server.go
F2. DB tables: 67 in datagov DB. No task_orchestrations, task_schedules, task_instances tables. Cited: m0153 (psql table listing)
F3. Drift: 3 instances in DB, 2 from API. Endpoint mismatch: config=8090, actual=8082. Token drift_kW87GP5QtMSn9HaslYkkVhXUAyjqS7GmCtG04U-Tn8Y. Cited: m0135 (drift instances), m0142 (ss -tlnp showing :8082)
F4. Vault: mini-vault-1.0 running, unsealed, token dev-token-please-change at 127.0.0.1:8200. Cited: m0136 (Vault status)
F5. Data sources: 2 existing (PG + MySQL). PG is live at localhost:5432, MySQL unreachable at 10.0.0.1. Cited: m0135 (data sources)
F6. Scripts: 5 entries (4 scripts + 1 folder). 1 in approving status. Cited: m0137 (scripts list)
F7. Lineage: 4 nodes, 5 edges (DB), 3 edges (API). No auto-population from sync. Cited: m0138 (lineage)
F8. Catalog: 0 entries, sync-runs listing returns 404. Cited: m0138 (catalog), m0139 (empty table list)
F9. Task frontend: 3 pages expect 23 endpoints. TaskOrchestration.tsx (5 API calls), TaskSchedule.tsx (8 API calls, has catch-block error-state bug), TaskOps.tsx (10 API calls). Cited: bg_f5a5777c output, task page source
F10. pgpool: Not installed. PostgreSQL direct on port 5432 only. Cited: m0152 (ss -tlnp shows postgres only)
F11. Supported data types: 13 types in drift/types.go. ClickHouse Registrable:false. MySQL/PG/Hive/StarRocks/Doris Registrable:true. Cited: backend/internal/modules/metadata/supported_types.go
F12. Vault credential flow: WriteSecret on create → DB stores secret_ref (credential_type='vault'). ReadSecret on test/sync. Cited: backend/internal/modules/metadata/datasource.go
F13. Drift handshake flow: POST provision → Handshake() → /api/v1/federation/handshake → token → store instance. Cited: backend/internal/platform/drift/client.go:Handshake()
F14. Sync flow: POST sync → validate source → ReadSecret from Vault → connect → collect schema → write asset_tables + asset_columns → write sync_run. No lineage edge population. Cited: backend/internal/modules/metadata/sync.go

## Decisions (with rationale)

D1. Task backend scope → stub only
Three pages need data but have no backend. Creating 13 tables + 23 handlers with in-memory JSON responses enables Playwright to verify rendering + interaction + error states. This is NOT production development — it's verification infrastructure. Rationale: user confirmed "模拟数据仅限未实现的功能".

D2. Clean slate first → rebuild from empty
Existing data (2 sources, 3 drift instances, 5 scripts) is stale and partially broken (MySQL unreachable, Drift endpoint mismatch). Deleting everything ensures the verification starts from known state. Rationale: need deterministic baseline for assertions.

D3. Wave ordering: setup → data → verify
Waves 1-2 (pgpool + clean slate + task backend) establish infrastructure. Waves 3-7 run functional modules in dependency order (sources → Drift → sync → catalog → scripts). Wave 8 (lineage + E2E) is the final integration layer. Rationale: data flow is strictly linear (source → sync → catalog, source → Drift).

D4. Playwright tests-after (not TDD)
The verification is exploratory — we don't know exact page selectors or API response shapes until the data is loaded. Tests-after ensures the E2E scripts match the actual rendered pages. Rationale: TDD would require mocking that defeats the purpose of real-data verification.

D5. Drift endpoint fix is a blocker
The existing DATAGOV_DRIFT_ADDR=8090 is wrong (actual Drift on 8082). All Drift provisioning will fail until this is fixed. Making it todo 11 in Wave 5 after clean slate ensures the fix applies to fresh instances.

## Scope IN

1. Data source creation with Vault credential storage
2. Connection testing (happy + fail)
3. Drift instance provisioning via handshake protocol
4. Data source → Drift binding
5. Metadata sync (table + column schema collection)
6. Asset catalog verification
7. Script development: create (4 dialects), edit, run, publish, version history
8. Task development: 13 DB tables, 23 route stubs, seed data, 3 page rendering + interaction
9. Data lineage graph: API + browser rendering
10. Playwright E2E: full happy path + error/edge cases
11. pgpool-II absence verification

## Scope OUT (Must NOT have)

1. No production task backend (scheduler, executor, retry, alerts)
2. No frontend code changes (except DriftIntegration endpoint fix if needed)
3. No AI / approvals / IAM / quality / security / standard module changes
4. No new infrastructure (databases, Docker, services)
5. No hardcoded mock data in frontend components
6. No unit tests (Playwright E2E only)
7. No Vault config changes
8. No DataModeling / DataSync / Flink / RealtimeCompute pages
9. No ClickHouse data source creation (Registrable:false)
10. No manual lineage edge population (edges are out of scope for this round)
11. No TaskSchedule error-state bug fix (document only)
12. No PG config changes (direct connection only, no pgpool)

## Open questions

(None — all forks resolved through exploration or interview.)

## Approval gate

status: awaiting-approval

<!-- When exploration is exhausted and unknowns are answered, set status: awaiting-approval. -->
<!-- That durable record is the loop guard: on a later turn read it and resume at the gate instead of re-running exploration. -->

## High-accuracy review

### Pass 1 — Native Momus subagent ✅ OKAY

Run: task(subagent_type="momus", ...) — bg_69e3adf0
Duration: 3m57s. Verdict: **OKAY**.
3 High + 2 Medium issues found and fixed (matrix numbering, missing dep, field counts, commit alignment, ghost row). Verified: 23 routes match api.ts, all referenced files exist.

### Pass 2 — Independent Codex CLI (gpt-5.5, xhigh) ✅ FIXED

Run: `codex review -m gpt-5.5 .omo/plans/func-verification-round1.md`
Config: ~/.codex/config.toml → fkclaw provider, base_url https://71newapi.71free.icu/v1, reasoning_effort xhigh
Duration: 2 passes + fix iteration. Verdict: 6 critical + 14 per-todo issues found. ALL FIXED.

Fixes applied:

- C1: ClickHouse scope — Todo 9 split into Phase A (MySQL optional) + Phase B (verify types in dropdown only). Todo 16: 2 scripts created (PG+MySQL), 2 dialects verified in dropdown only
- C2: Clean slate safety — Todo 2 now has 4 phases (backup pg_dump → dry-run COUNT → BEGIN DELETE → verify+COMMIT/ROLLBACK)
- C3: .env.local in commit — Removed from commit strategy; Todo 11 Commit: Y → N
- C4: E2E API contradiction — Todo 19 separates UI (browser) from HTTP (fetch/curl) verification
- C5: Build command — Success criteria now `npx.cmd vite build --emptyOutDir=false`
- C6: Lineage three-way conflict — Must NOT line 5: "edges are out of scope". TL;DR updated
- Todo 8: Vault token → references `DATAGOV_VAULT_TOKEN` from .env.local
- Dependency matrix: Row 9 renamed, blocks updated to 10,13,14,16
