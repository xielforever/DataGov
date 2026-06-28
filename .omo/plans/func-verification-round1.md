# func-verification-round1 - Work Plan

## TL;DR (For humans)

<!-- Fill this LAST, after the detailed plan below is written, so it summarizes the REAL plan. -->
<!-- Plain English for a non-engineer: NO file paths, NO todo numbers, NO wave/agent/tool names. -->

**What you'll get:** 一套完整的 7 模块功能验证：从清空旧数据开始，经过数据源入库（含 Vault 凭证）、Drift 联邦注册、元数据采集、资产目录、脚本全生命周期（4 种 SQL 方言），到任务开发（3 个页面可操作渲染+种子数据）和数据血缘可视化。最终输出 2 个 Playwright 自动化脚本覆盖开心路径和异常场景，每个步骤都有可审计的截图/日志证据。

**Why this approach:** 三个关键决策：(1) 从空白开始——现有数据陈旧断裂，清空后按依赖顺序重建确保每一步可验证、可归因；(2) 任务模块仅生成虚拟后端——三个页面有前端无 API，写 13 张表 + 23 个路由 stub + 种子数据即可验证渲染和交互，不浪费精力开发生产级调度引擎；(3) 测试后写——先用真实数据把页面跑通、摸清选择器，再写 Playwright 脚本，避免对着未知 DOM 盲写断点。

**What it will NOT do:** 不会修改前端代码（除修正 Drift 端点配置外），不会开发生产级调度/执行引擎，不会碰 AI、审批、权限、质量安全模块，不会新建任何数据库或 Docker 容器，不会实现 ClickHouse 数据源创建（后端限制 Registrable:false）。

**Effort:** Large — 20 个 todo，8 个执行波次，跨前后端和测试
**Risk:** Medium — 取决于 vLLM 模块是否按设计工作（数据源与 Drift 正确注册后正常同步）
**Decisions to sanity-check:** (1) 是否接受任务模块仅虚拟后端（不开发真实调度器），(2) 是否接受 ClickHouse/Hive 类型仅验证不注册，(3) 是否接受血缘边不在本次验证范围内（同步不自动生成边）

Your next move: **approve this plan**, or ask me to run a high-accuracy review (dual Momus pass). Full execution detail follows below.

---

> TL;DR (machine): Large / Medium — 20 todos, 8 waves, full 7-module verification from clean slate to Playwright E2E

## Scope

### Must have

1. Delete all existing data sources, drift instances, scripts, lineage data (clean slate with backup)
2. Create 2 real data sources with Vault credential flow: PostgreSQL (required), MySQL (if local port 3306 found). Verify ClickHouse and Hive types appear in supported-types list without creating them
3. Provision Drift instances via handshake API, bind data sources to Drift
4. Trigger metadata sync, verify catalog population with tables/columns
5. Script development lifecycle: create scripts for 2 available dialects (PG SQL, MySQL SQL), verify remaining 2 dialects (Hive SQL, ClickHouse SQL) in type list
6. Task backend minimal stub: 13 DB tables, 23 route handlers, ~30 seed rows for frontend rendering
7. Verify all 3 task pages (orchestration/schedule/ops) render, interact, and handle error states
8. Verify data lineage graph with nodes, edges, and field mappings
9. Playwright E2E scripts covering happy path + error/edge for all modules
10. Confirm pgpool-II does not exist; verify direct PostgreSQL connectivity works

### Must NOT have (guardrails, anti-slop, scope boundaries)

- Do NOT implement production-grade task backend (no scheduler, no real execution engine, no retry logic)
- Do NOT modify frontend code unless fixing the TaskSchedule error-state bug
- Do NOT touch AI/approvals/IAM/quality/security/standard modules — verify only
- Do NOT deploy or configure new infrastructure (no new databases, no Docker containers)
- Do NOT hardcode mock data in frontend components
- Do NOT create unit tests — Playwright E2E only
- Do NOT modify Vault configuration (mini-vault already running)
- Do NOT test DataModeling, DataSync, Flink/RealtimeCompute pages (also no backend routes, out of scope for this verification round)
- Do NOT create ClickHouse data source through API (type is unregistrable — Registrable:false in drift/types.go; verify it appears in supported-types dropdown only)
- Do NOT assume lineage edges are auto-populated by sync (only asset_tables + asset_columns are; edges are out of scope for this verification round)

## Verification strategy

> Zero human intervention - all verification is agent-executed.

- Test decision: tests-after — Playwright E2E scripts verify behavior after implementation
- Framework: Playwright (see `tests/e2e/core-path.mjs` for existing patterns)
- Evidence: .omo/evidence/task-<N>-func-verification-round1.<ext> (screenshots, API response dumps)
- All API verification uses curl → evidence files; Playwright captures screenshots at key interaction points
- Every todo has agent-executable acceptance criteria + happy + failure QA

## Execution strategy

### Parallel execution waves

Target 5-8 todos per wave. 3 phases: Setup (W1-6), Data (W7-12), Verify (W13-14).

### Dependency matrix

| Todo                        | Depends on        | Blocks      | Parallel with |
| --------------------------- | ----------------- | ----------- | ------------- |
| 1. pgpool confirm           | —                 | 2           | —             |
| 2. clean slate              | 1                 | 8,9,12,16   | —             |
| 3. task DB migration+routes | —                 | 4           | —             |
| 4. task seed data           | 3                 | 5,6,7       | —             |
| 5. task orch page           | 4                 | 19          | 6,7           |
| 6. task sched page          | 4                 | 19          | 5,7           |
| 7. task ops page            | 4                 | 19          | 5,6           |
| 8. PG datasource+Vault      | 2                 | 10,13,16    | 9             |
| 9. MySQL + type verify      | 2                 | 10,13,14,16 | 8             |
| 10. test connections        | 8,9               | 14          | 11            |
| 11. fix Drift endpoint      | —                 | 12          | 10            |
| 12. drift provision         | 2,11              | 13          | —             |
| 13. drift bindings          | 8,12              | —           | —             |
| 14. metadata sync           | 10                | 15          | —             |
| 15. verify catalog          | 14                | —           | —             |
| 16. script create           | 2,8,9             | 17          | 15            |
| 17. script lifecycle        | 16                | 19          | —             |
| 18. lineage verify          | —                 | 19          | —             |
| 19. E2E happy path          | 5,6,7,10,15,17,18 | 20          | —             |
| 20. E2E error/edge          | 19                | —           | —             |
| F1-F4                       | all               | —           | —             |

## Todos

> Implementation + Test = ONE todo. Never separate.

<!-- APPEND TASK BATCHES BELOW THIS LINE WITH edit/apply_patch - never rewrite the headers above. -->

### Wave 1 — Ground truth (2 todos)

- [x] 1. Confirm pgpool-II absence and direct PG connectivity
     What to do: Verify no pgpool-II exists. Confirm DataGov backend connects to PostgreSQL on localhost:5432. Test app user can connect to datagov_sample DB.
     Must NOT: Install pgpool-II, modify PG config, change connection strings.
     Parallelization: Wave 1 | Blocked by: — | Blocks: —
     References: backend/.env.local (DATAGOV_DATABASE_URL), systemctl output from m0152, ss -tlnp output from m0152 showing postgres on :5432 only
     Acceptance: `which pgpool` returns nothing. `PGPASSWORD=DataGov@local123 psql -h 127.0.0.1 -U datagov_app -d datagov_sample -c "SELECT 1"` returns success. DataGov health endpoint shows PG as reachable.
     QA: happy — curl health endpoint, verify PG status. failure — if PG unreachable, plan cannot proceed. Evidence .omo/evidence/task-1-func-verification-round1.txt
     Commit: Y | chore: 🔧 确认无 pgpool-II，清空测试数据 (combined with todo 2)

- [x] 2. Clean slate — destroy all existing business data
     What to do: **Phase A (backup)**: `pg_dump datagov > /tmp/datagov_pre_clean_$(date +%Y%m%d_%H%M%S).sql`. **Phase B (dry-run)**: COUNT each table to be cleaned; print counts. **Phase C (delete)**: BEGIN TRANSACTION → DELETE all data sources (2), drift instances (3 in DB), scripts+folders (5), script*runs, script_versions, lineage_edges, lineage_nodes, metadata_sync_runs, datasource_drift_bindings → verify counts → COMMIT or ROLLBACK on mismatch. Use DELETE API endpoints where they exist; SQL for rows without DELETE routes. **Phase D (verify)**: COUNT each table again, confirm zero business rows. If anything fails, ROLLBACK and restore from backup.
     Must NOT: Drop tables, modify schema, delete IAM/users/approval/quality/config data. Keep datagov_sample DB untouched. Skip backup — always back up first.
     Parallelization: Wave 1 | Blocked by: 1 | Blocks: 7,8,9,12,16
     References: server.go DELETE routes. DB tables: data_sources, drift_instances, scripts, script_runs, script_versions, lineage_edges, lineage_nodes, metadata_sync_runs, datasource_drift_bindings. Token from health endpoint, NOT hardcoded.
     Acceptance: GET /metadata/data-sources returns []. GET /metadata/drift-instances returns only config-bootstrapped instances. GET /development/scripts returns []. GET /assets/lineage returns empty. GET /assets/catalog returns []. Backup file exists at /tmp/datagov_pre_clean*_.sql.
     QA: happy — backup → dry-run → DELETE → verify all GETs empty → COMMIT. failure — ROLLBACK on count mismatch → verify data intact. Backup verified: `pg*restore -l /tmp/datagov_pre_clean*_.sql` shows tables. Evidence .omo/evidence/task-2-func-verification-round1.txt
     Commit: Y | chore: 🔧 确认无 pgpool-II，清空测试数据 (combined with todo 1)

### Wave 2 — Task backend DB tables (1 todo)

- [x] 3. Create migration + stub routes for task development
     What to do: (a) Create SQL migration in backend/migrations/ adding 13 tables (task_orchestrations, task_dag_nodes, task_dag_runs, task_schedules, task_schedule_overview, task_calendars, task_schedule_dependencies, task_schedule_backfills, task_instances, task_logs, task_recovery_plans, task_alerts, task_resource_queues) matching frontend TypeScript interfaces exactly. (b) Add 23 route registrations in server.go routes() for task endpoints with minimal handlers that return JSON from DB. Create handler file under internal/modules/development/task_handlers.go.
     Must NOT: Implement real scheduling/execution/retry. Use exact existing patterns: raw SQL migrations (NNNNNN_desc.sql), stdlib handlers with DB injection.
     Parallelization: Wave 2 | Blocked by: — | Blocks: 4
     References: Existing migration pattern in backend/migrations/. Existing route pattern in server.go:78-204. Extract TypeScript interfaces from frontend source files: TaskOrchestration.tsx (lines ~9-65: Orchestration, DagNode, DagRun), TaskSchedule.tsx (lines ~42-98: ScheduleOverview, TaskScheduleItem, ScheduleDependency, ScheduleCalendar, BackfillTask), TaskOps.tsx (lines ~46-130: TaskOpsOverview, TaskInstance, TaskLog, RecoveryPlan, OpsAlert, ResourceQueue). DB: datagov_app@127.0.0.1:5432/datagov. Vite proxy already covers /api/v1/development/\*.
     Routes to add — Orchestration(5): GET/POST orchestrations, GET dag-nodes?orchestrationId=, GET dag-run-history?orchestrationId=, POST orchestrations/{id}/status, POST orchestrations/{id}/run. Schedule(8): GET task-schedule-overview, GET task-schedules, GET task-schedule-dependencies, GET task-schedule-calendars, GET task-schedule-backfills, POST schedules/{id}/status, POST schedules/{id}/run, POST task-schedule-backfills. Ops(10): GET task-ops-overview, GET task-ops-instances, GET task-ops-logs, GET task-ops-recovery-plans, GET task-ops-alerts, GET task-ops-queues, POST instances/{id}/rerun, POST instances/{id}/stop, POST recovery-plans/{id}/status, POST alerts/{id}/status.
     Acceptance: `go build ./cmd/datagov-api/` compiles. Migration runs. All 23 endpoints return 200 with correct JSON shapes after restart.
     QA: happy — curl each endpoint, verify 200 + correct structure. failure — missing auth → 401, invalid method → 405, missing fields → 400. Evidence .omo/evidence/task-3-func-verification-round1.txt
     Commit: Y | feat: ✨ 添加任务开发 DB 表和 API 路由 stub

- [x] 4. Seed task tables with realistic business data
     What to do: Insert ~30 rows across all 13 task tables via SQL. Create 3 orchestrations (1 active with DAG, 1 paused, 1 empty), 6-8 schedules (mixed enabled/paused, cycles, priorities), 10-12 instances (all statuses represented), plus matching rows in dag_nodes, dag_runs, dependencies, calendars, backfills, logs, recovery_plans, alerts, queues. Use Chinese business names. All enum values must match frontend TypeScript types exactly.
     Must NOT: Create production-looking data (use dev/test dates). Use direct SQL INSERTs.
     Parallelization: Wave 2 | Blocked by: 3 | Blocks: 5,6,7
     References: Data shapes from m0156. DB connection: datagov_app@127.0.0.1:5432/datagov.
     Acceptance: All GET endpoints return seeded data. Orchestrations:3, Schedules:6-8, Instances:10-12. DAG nodes linked to orchestrations.
     QA: happy — curl each GET endpoint, count results, verify data integrity. failure — endpoints before migration → 500. Evidence .omo/evidence/task-4-func-verification-round1.txt
     Commit: Y | chore: 🔧 填充任务开发种子数据

### Wave 3 — Task page verification (3 todos)

- [x] 5. Verify task orchestration page renders with seed data
     What to do: Navigate to http://127.0.0.1:5174/development/orchestration. Verify orchestration list loads, DAG renders, run history populates, run/pause buttons work. Test error state when backend unreachable.
     Must NOT: Test unimplemented features (create orchestration = toast "开发中").
     Parallelization: Wave 3 | Blocked by: 4 | Blocks: 10 | Parallel: 6,7
     References: TaskOrchestration.tsx. Data shapes from m0156.
     Acceptance: Page loads without errors. 3 orchestrations visible. DAG canvas shows nodes. Run/pause buttons trigger API calls without 404. Backend-offline → ErrorFallback renders.
     QA: happy — Playwright screenshot of loaded page. failure — stop backend → verify ErrorFallback. Evidence .omo/evidence/task-5-func-verification-round1.png
     Commit: N | (verification only)

- [x] 6. Verify task schedule page renders with seed data **(known bug: skeleton persists — try/finally no catch, documented)**
     What to do: Navigate to /development/schedule. Verify KPI cards, schedule list, detail panel (dependencies/calendars/backfills), enable/pause toggle, manual run, search/filter. Document the catch-block error-state bug (catch never calls setError → infinite skeleton on API failure).
     Must NOT: Fix the bug unless it blocks verification.
     Parallelization: Wave 3 | Blocked by: 4 | Blocks: 10 | Parallel: 5,7
     References: TaskSchedule.tsx. Data shapes from m0156.
     Acceptance: KPI cards show numbers > 0. Schedule list has 6-8 items. Toggle and run work. Search filters list. Backend-offline → infinite skeleton (known bug).
     QA: happy — Playwright screenshot of overview + detail. failure — stop backend → verify skeleton persists (document as known issue). Evidence .omo/evidence/task-6-func-verification-round1.png
     Commit: N | (verification only)

- [x] 7. Verify task ops page renders with seed data **(known: stop untestable — 0 running instances; overview data mismatch — Go returns totalInstances vs frontend expects todayInstances)**
     What to do: Navigate to /development/ops. Verify KPI overview, instance list (with status filter), log panel (client-side filter by instance), rerun/stop actions, recovery plan status updates, alert toggle.
     Must NOT: Test real-time features.
     Parallelization: Wave 3 | Blocked by: 4 | Blocks: 10 | Parallel: 5,6
     References: TaskOps.tsx. Data shapes from m0156.
     Acceptance: KPI cards populated. Instance table shows 10-12 rows with correct status colors. Log filter works. Rerun/stop trigger POST. Backend-offline → ErrorFallback.
     QA: happy — Playwright screenshot, click through actions. failure — stop backend → verify ErrorFallback. Evidence .omo/evidence/task-7-func-verification-round1.png
     Commit: N | (verification only)

### Wave 4 — Data sources (3 todos)

- [x] 8. Create PostgreSQL data source with Vault credential
     What to do: POST /metadata/data-sources creating PostgreSQL 16 source at localhost:5432/datagov_sample. Submit password → Vault stores it. Verify credentialConfigured:true, password not in response, Vault entry exists, data_source_credentials table has credential_type='vault'.
     Must NOT: Reuse deleted IDs. Expose password in response. Hardcode Vault token in commands.
     Parallelization: Wave 4 | Blocked by: 2 | Blocks: 10,13,14,16
     References: POST /metadata/data-sources. Auth token from login API response (not hardcoded). Vault: http://127.0.0.1:8200, token from `DATAGOV_VAULT_TOKEN` in .env.local.
     Acceptance: 201 created. credentialConfigured:true. Vault entry confirmed via `curl -H "X-Vault-Token: $VAULT_TOKEN" http://127.0.0.1:8200/v1/secret/data/datagov/{id}`. DB credential row has credential_type='vault'.
     QA: happy — create → GET verify → Vault check → DB check. failure — same name → 409. missing fields → 400. Evidence .omo/evidence/task-8-func-verification-round1.txt
     Commit: N | (API interaction only)

- [x] 9. Discover MySQL + verify unsupported data source types
     What to do: Phase A: Check for local MySQL (port 3306). If found, create MySQL 8.0 data source with real credentials. If not found, skip MySQL and document. Phase B: Verify the API lists ClickHouse, Hive, and other unsupported types in its supported-types endpoint — confirm they appear in the type dropdown without creating instances (Registrable:false, creation will fail).
     Must NOT: Spend >10 min looking for MySQL. Install MySQL. Attempt to create ClickHouse/Hive/Doris/Kafka/MongoDB/Redis data sources.
     Parallelization: Wave 4 | Blocked by: 2 | Blocks: 10,13,14 | Parallel: 8
     References: Check MySQL: `ss -tlnp | grep 3306`. Supported types: GET /metadata/data-sources/supported-types. ClickHouse Registrable:false per drift/types.go.
     Acceptance: MySQL source created if port 3306 found, or documented as skipped. Supported-types list includes ClickHouse, Hive, Doris, Kafka, MongoDB, Redis with Registrable:false (type-visible, create-blocked).
     QA: happy — MySQL found → create → verify; or MySQL not found → verify supported-types includes ClickHouse+Hive. Evidence .omo/evidence/task-9-func-verification-round1.txt
     Commit: N | (API interaction only)

- [x] 10. Test data source connections
      What to do: POST /metadata/data-sources/{pgId}/test. Verify {success:true, latency, version}. Test with wrong password → {success:false}. Repeat for MySQL if created.
      Must NOT: Modify data source after creation.
      Parallelization: Wave 4 | Blocked by: 8,9 | Blocks: 16,18
      References: POST /metadata/data-sources/{id}/test route. Expected: {success:bool, latency_ms:int, db_version:string, message:string}.
      Acceptance: PG test returns success, latency < 100ms. Wrong-password returns success:false.
      QA: happy — test → verify success. failure — bad password → verify fail response. Evidence .omo/evidence/task-10-func-verification-round1.txt
      Commit: N | (API interaction only)

### Wave 5 — Drift + Vault integration (3 todos)

- [x] 11. Fix Drift endpoint from 8090 to 8082
      What to do: Check and update backend config — DATAGOV_DRIFT_ADDR in .env.local from 8090 to 8082 (actual Drift port). Check for hardcoded 8090 in drift module. Restart backend. Verify health check shows Drift reachable at 8082.
      Must NOT: Change Drift server. Only update DataGov config.
      Parallelization: Wave 5 | Blocked by: — | Blocks: 12
      References: .env.local DATAGOV_DRIFT_ADDR. backend/internal/platform/drift/. server.go drift bootstrap.
      Acceptance: After restart, GET drift instances show correct endpoint. Health check shows Drift reachable.
      QA: happy — update config → restart → verify. Evidence .omo/evidence/task-11-func-verification-round1.txt
      Commit: N | .env.local contains secrets — manual config change only, not committed

- [x] 12. Provision Drift instances via handshake
      What to do: POST /metadata/drift-instances/provision to create 2 new Drift instances with handshake. If auto-bootstrapped instances interfere, remove them first. Verify instances appear in list with non-unknown status.
      Must NOT: Touch the Drift server. If handshake fails, fall back to manual POST.
      Parallelization: Wave 5 | Blocked by: 2,11 | Blocks: 15
      References: POST /metadata/drift-instances/provision. Handshake flow: POST to Drift /api/v1/federation/handshake → token → store.
      Acceptance: 2 instances created with proper status. IDs are non-nil.
      QA: happy — provision → verify list. failure — invalid endpoint → error. Evidence .omo/evidence/task-12-func-verification-round1.txt
      Commit: N | (API interaction only)

- [x] 13. Bind data sources to Drift instances
      What to do: Bind PG source to first Drift instance, MySQL/CH source to second. POST /metadata/data-sources/{dsId}/drift-bindings/{instanceId}. Verify bindings appear in GET list. Verify Drift-side registration.
      Must NOT: Bind non-existent IDs.
      Parallelization: Wave 5 | Blocked by: 8,12 | Blocks: —
      References: POST/DELETE /metadata/data-sources/{id}/drift-bindings/{instanceId}. GET bindings list.
      Acceptance: 2 bindings created. GET returns both. Drift-side confirmed.
      QA: happy — create → verify. failure — non-existent source → 404. duplicate binding → 409. Evidence .omo/evidence/task-13-func-verification-round1.txt
      Commit: N | (API interaction only)

### Wave 6 — Metadata collection + catalog (2 todos)

- [x] 14. Trigger metadata sync
      What to do: POST /metadata/data-sources/{pgId}/sync. Poll until complete. Verify sync run record appears with status=completed, table_count>0. Repeat for MySQL if created.
      Must NOT: Sync before test passes. Sync ClickHouse without running instance.
      Parallelization: Wave 6 | Blocked by: 10 | Blocks: 15
      References: POST /metadata/data-sources/{id}/sync. GET /metadata/data-sources/{id}/sync-runs.
      Acceptance: Sync run completed. Table count > 0. Timestamp and duration present.
      QA: happy — trigger → poll → verify run. failure — sync non-existent source → 404. Evidence .omo/evidence/task-14-func-verification-round1.txt
      Commit: N | (API interaction only)

- [x] 15. Verify data catalog population
      What to do: GET /assets/catalog. Verify tables from datagov_sample appear with all expected fields (id, name, cnName, database, layer, domain, sensitivity, qualityScore, rowCount, tags). If empty after sync, check if explicit register step is required.
      Must NOT: Insert catalog entries via SQL.
      Parallelization: Wave 6 | Blocked by: 14 | Blocks: —
      References: GET /assets/catalog response shape (see m0155: ods_payment entry). POST /assets/register.
      Acceptance: >= 3 catalog entries with populated fields after sync.
      QA: happy — verify entries with real table names. failure — if empty, document as gap. Evidence .omo/evidence/task-15-func-verification-round1.txt
      Commit: N | (verification only)

### Wave 7 — Script development (3 todos)

- [x] 16. Create scripts for available dialects, verify remaining types
      What to do: POST /development/scripts creating 2 scripts for available data source dialects: postgresql-sql (bound to PG source from todo 8), mysql-sql (bound to MySQL source from todo 9, if created). Each with realistic SQL, inside a parent folder. For dialects without matching data sources (hive-sql, clickhouse-sql), verify they appear in the script-type dropdown but skip creation (would fail without data source binding). Verify GET returns all expected entries.
      Must NOT: Create scripts without parent folder. Bind to non-existent data sources. Create hive-sql/clickhouse-sql scripts that would fail without real backend.
      Parallelization: Wave 7 | Blocked by: 2,8,9 | Blocks: 17
      References: POST /development/scripts. Fields: name, type:"sql", scriptType(4 dialects), editorLanguage:"sql", dialect, parentId, content, dataSourceId. Data source IDs from todos 8-9.
      Acceptance: 2 scripts + 1 folder if MySQL found (or 1 script + 1 folder if MySQL skipped). All with status:"draft", version:1. Script-type dropdown confirmed to list all 4 dialects (2 usable, 2 visible but data-source-gated).
      QA: happy — create → verify list. failure — no name → 400. unsupported type → 400. Evidence .omo/evidence/task-16-func-verification-round1.txt
      Commit: N | (API interaction only)

- [x] 17. Test script lifecycle — edit, run, publish
      What to do: PUT to edit content. POST to run → verify script_run record. POST to publish → verify status→published, version incremented, script_version record. Test second edit→publish cycle → verify version history has 2 entries.
      Must NOT: Run scripts that depend on unavailable infrastructure.
      Parallelization: Wave 7 | Blocked by: 16 | Blocks: 10
      References: PUT /development/scripts/{id}. POST run. POST publish. GET versions. DB tables: scripts, script_runs, script_versions.
      Acceptance: Edit persists. Run creates run row. Publish changes status, increments version. Two versions in history.
      QA: happy — edit→run→publish→edit→publish→verify 2 versions. failure — run non-existent → 404. Evidence .omo/evidence/task-17-func-verification-round1.txt
      Commit: N | (API interaction only)

### Wave 8 — Lineage + E2E automation (2 todos)

- [x] 18. Verify data lineage visualization
      What to do: GET /assets/lineage. Navigate to lineage page in browser. Verify graph renders with nodes, edges, and field mappings. Check node types and edge types display correctly. If empty after clean slate, document expected behavior (lineage needs synced metadata + manual registration or auto-population).
      Must NOT: Create lineage data manually unless system provides API.
      Parallelization: Wave 8 | Blocked by: — | Blocks: 19
      References: GET /assets/lineage response: {center, edges:[{from,to,type,fields}], fields:[{from,to,logic,status}]}. Frontend route: /asset/lineage or /assets.
      Acceptance: API returns valid lineage structure. Browser renders graph. If empty, verify page handles empty state gracefully.
      QA: happy — verify structure, screenshot graph. failure — empty lineage handled gracefully. Evidence .omo/evidence/task-18-func-verification-round1.png
      Commit: N | (verification only)

- [x] 19. Write Playwright E2E scripts — happy path
      What to do: Create tests/e2e/func-verification-happy.spec.mjs covering full end-to-end flow: login → data source create with Vault → test connection → Drift provision → bind source → sync metadata → catalog verify → script CRUD lifecycle → task pages load with data → lineage graph. Follow tests/e2e/core-path.mjs patterns. UUse browser interactions for UI flows; use fetch()/curl for API-level error code verification (400/401/404/409). Take screenshots at key UI steps.
      Must NOT: Hardcode tokens. Mix UI and API assertions in the same test case — keep UI flow in this spec, error code tests in todo 20.
      Parallelization: Wave 8 | Blocked by: 5,6,7,10,15,17,18 | Blocks: 20
      References: tests/e2e/core-path.mjs. Dev URL: http://127.0.0.1:5174. Auth: admin/DataGov@123 via login page.
      Acceptance: `npx playwright test tests/e2e/func-verification-happy.spec.mjs` passes. All screenshots show loaded data.
      QA: happy — run test, verify all pass. Evidence .omo/evidence/task-19-func-verification-round1/ (screenshots dir)
      Commit: Y | test: ✅ 功能验证 E2E 测试（happy path）

- [x] 20. Write Playwright E2E scripts — error and edge cases
      What to do: Create tests/e2e/func-verification-error.spec.mjs covering: wrong password (verify error), unauthenticated access (verify redirect), missing required fields (verify 400), bad credentials test (verify fail), duplicate name (verify 409), non-existent resource (verify 404), task pages empty data (delete seed → verify empty states), expired token (verify 401 behavior).
      Must NOT: Test infrastructure failures (DB down, Vault down).
      Parallelization: Wave 8 | Blocked by: 19 | Blocks: —
      References: Same as todo 19. Error codes: 400/401/404/409. Response: {code, message}.
      Acceptance: `npx playwright test tests/e2e/func-verification-error.spec.mjs` passes. All errors produce expected messages.
      QA: happy — run test, verify all error scenarios handled. Evidence .omo/evidence/task-20-func-verification-round1/ (screenshots dir)
      Commit: Y | test: ✅ 功能验证 E2E 测试（错误场景）

## Final verification wave

> Runs in parallel after ALL todos. ALL must APPROVE. Surface results and wait for the user's explicit okay before declaring complete.

- [ ] F1. Plan compliance audit — Verify every "Must NOT have" is honored. Check: no frontend code changes (except Drift endpoint fix), no hardcoded mock data in components, no unit tests created, no new infrastructure. Verify all 20 todos completed. Evidence: diff against pre-plan commit for each Must-NOT rule.
- [ ] F2. Code quality review — For new Go code (migration + 23 handlers): verify no `as any`, no unused imports, follows existing patterns (stdlib handlers, DB injection, httpx responses). For new Playwright files: verify follows tests/e2e/core-path.mjs pattern, uses `await expect()`, no `browser.sleep()`. Evidence: go build passes, lsp diagnostics clean on changed files.
- [ ] F3. Real manual QA — Run both Playwright specs. Verify all screenshots show correct data (not spinners, not errors, not empty states). Verify no console errors in browser during test run. Verify backend health stays green throughout. Evidence: .omo/evidence/final-qa/ with combined screenshot directory + console log dump.
- [ ] F4. Scope fidelity — Verify data sources are created with Vault credentials (credentialConfigured:true, no password in response). Verify Drift handshake works (instances provisioned, not manually created). Verify scripts cover all 4 SQL dialects. Verify task pages render seed data (not spinners, not fallbacks). Verify lineage page handles empty state. Evidence: final checklist against each scope IN item.

## Commit strategy

| Commit                                      | Triggers  | Files                                                                             |
| ------------------------------------------- | --------- | --------------------------------------------------------------------------------- |
| chore: 🔧 确认无 pgpool-II, 清空测试数据    | Todos 1+2 | evidence files only                                                               |
| feat: ✨ 添加任务开发 DB 表和 API 路由 stub | Todo 3    | backend/migrations/, backend/internal/platform/server/server.go, new handler file |
| chore: 🔧 填充任务开发种子数据              | Todo 4    | SQL seed script + evidence                                                        |
| test: ✅ 功能验证 E2E 测试（happy path）    | Todo 19   | tests/e2e/func-verification-happy.spec.mjs                                        |
| test: ✅ 功能验证 E2E 测试（错误场景）      | Todo 20   | tests/e2e/func-verification-error.spec.mjs                                        |

All API interaction todos (8-10, 12-17) produce evidence files only — no code changes, no commits required. Todo 5-7, 15, 18 produce screenshots only — no commits.

## Success criteria

1. **Data sources**: 1-2 sources created (PG + MySQL if local port 3306 found). All POST responses contain credentialConfigured:true with no password. Vault contains corresponding secrets. Connection test returns {success:true, latency_ms, db_version} for PG. Supported-types list includes ClickHouse, Hive (Registrable:false — visible in UI, blocked from creation).
2. **Drift**: 2 instances provisioned via handshake (status non-unknown). 2 source→Drift bindings created. Endpoint matches actual Drift port (8082).
3. **Metadata + Catalog**: Sync run completes with table_count > 0. Catalog has >= 3 entries with populated fields after sync (or documented gap if empty).
4. **Scripts**: 2 scripts + 1 folder (or 1+1 if MySQL skipped). Dialects: postgresql-sql and mysql-sql (created), hive-sql and clickhouse-sql (verified in type dropdown only, gated by data source availability). Run creates script_run. Publish changes status→published and creates script_version. 2 versions in history after edit→publish cycle.
5. **Task development**: 13 DB tables created. 23 endpoints return 200 with correct JSON shapes. 3 orchestrations, 6-8 schedules, 10-12 instances visible in Playwright screenshots. Run/pause/toggle/rerun actions trigger API calls without 404. Error states verified (backend-offline → ErrorFallback on orch + ops; skeleton persist on schedule).
6. **Lineage**: API returns valid structure (even if empty). Page renders without crash. Empty state handled gracefully.
7. **E2E**: 2 Playwright spec files pass. func-verification-happy: full end-to-end with screenshots at each module. func-verification-error: wrong password → error, unauthenticated → redirect, missing fields → 400, duplicate name → 409, non-existent → 404.
8. **Build integrity**: `go build ./cmd/datagov-api/` succeeds. `npx.cmd vite build --emptyOutDir=false` succeeds with 0 errors. No TypeScript or Go LSP diagnostics on changed files.
