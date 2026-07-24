# project-control-system - Work Plan

## TL;DR (For humans)

<!-- Fill this LAST, after the detailed plan below is written, so it summarizes the REAL plan. -->
<!-- Plain English for a non-engineer: NO file paths, NO todo numbers, NO wave/agent/tool names. -->

**What you'll get:** A 6-phase development roadmap that brings the DataGov platform to full production readiness — 55 tasks across 8 execution waves. We fix every known gap: 2 broken tests, a 161KB monolithic server file with 3 inline modules (quality, security, standard), 1 missing module (service), 13 type-safety `as any` violations, 3 frontend pages that don't connect to real APIs, and 5 missing CRUD route groups. Plus a quality-gate system with automated CI checks (go vet / go build / vite build / tsc per phase), and a detailed todo backlog where every task includes exact command-level acceptance criteria and QA scenarios.

**Why this approach:** Fix broken things first (Phase 1: tests + CI), then split the monolith so multiple developers can work without conflicts (Phase 2), then fill every known backend gap (Phase 3), then harden the frontend (Phase 4), then build the test infrastructure that should have existed from day one (Phase 5), and finally polish for production (Phase 6). Each phase has a hard exit gate with specific verification commands — you don't move forward until the current phase passes all checks. This is a completion-and-hardening plan, not a feature plan.

**What it will NOT do:** No new features, no UI redesign, no framework migration, no database schema changes beyond fixing migration numbering. No fixing the 343 pre-existing TS errors. No iam_mfa_devices work (table does not exist). Purely completing existing partial implementations and making them production-grade.

**Effort:** Large — 55 tasks, 6 phases, 8 waves, 3–6 months
**Risk:** Medium — the split-monolith phase (Phase 2) is riskiest: extracting 1,500+ lines of inline handlers from server.go must preserve all 80+ API contracts
**Decisions to sanity-check:** (1) Vitest for frontend unit tests (explicitly approved, overrides AGENTS.md constraint), (2) Service module: stub in Phase 2, full in Phase 4, (3) TDD for new modules (quality/security/standard/service), tests-after for existing code

Your next move: approve, or run a high-accuracy dual-Momus review first. Full execution detail follows below.

---

> TL;DR (machine): Large effort, 50 todos over 6 phases / 8 waves, 3 deliverables (Roadmap + Control System + Backlog)

## Scope

### Must have

- Fix 2 failing Go tests (metadata build error + `t` shadowing, balancer runtime panic)
- Fix CI pipeline: add tsc --noEmit to frontend-lint, make e2e-tests non-manual
- Fix missing migration number 000015 (18 migrations → target 19)
- Verify and fix approvals route wiring in server.go
- Split 161KB server.go: extract quality, security, standard inline handlers into dedicated `modules/*/` packages (task-orchestration handlers are inline in server.go — extraction is optional cleanup, not a separate module)
- Create `modules/service/` package with minimal stub (matching existing inline pattern)
- Fill missing CRUD routes (ai_prompt_templates, ai_quota_policies, asset_columns, risk accounts, risk roles)
  Note: iam_mfa_devices table does NOT exist — excluded from scope
- Replace hardcoded analytics data in quality/security handlers with real DB queries
- Remove all 13 `as any` occurrences from `src/` directory
- Connect RegisterForm, ForgotPasswordForm, DataGovernancePanel to real API
- Add Vitest frontend test infrastructure (from zero)
- Add Go integration tests for new modules (quality, security, standard, service)
- Create per-phase quality-gate checklists with automated verification
- Generate ~50-task backlog with dependencies, references, acceptance criteria, and agent-executed QA
- Update PROJECT_STATUS.md at each phase completion

### Must NOT have (guardrails, anti-slop, scope boundaries)

- NO new feature development beyond completing existing partial implementations
- NO UI redesign, theme changes, or layout restructuring
- NO framework migration (React 19, Vite 7, Tailwind 4, Go stdlib — all stay)
- NO database schema redesign (only fix migration numbering gap)
- NO third-party integration changes (Drift, Vault — stay as-is)
- NO infrastructure changes (systemd services, ports — stay as-is)
- NO TypeScript strictness changes (keep existing tsconfig.json)
- NO new dependencies (no zustand, redux, gin, chi, echo, etc.)
- NO hardcoded business mock data in React components (must route through api.ts)
- NO fixing the 343 pre-existing TS errors (documented in fix-5-codex-issues draft — out of scope)
- NO creating iam_mfa_devices migration or routes (table does not exist yet; deferred to future feature work)
- NO new database tables (only verify/fix existing migrations 000001-000019)

## Prerequisites

> Decisions from sibling drafts that this plan inherits:

- **fix-5-codex-issues**: `tsc --noEmit` removal from CI (F1) — this plan's CI fixes (1.3, 1.4, 5.6) must NOT conflict with that removal. Migration 000019 already exists (created by fix-5-codex-issues). The 343 pre-existing TS errors remain out of scope.

## Verification strategy

> Zero human intervention - all verification is agent-executed.

- Test decision: TDD for new modules (quality, security, standard, service); tests-after for existing code
- Go test framework: stdlib `testing` package (follows existing pattern in `supported_types_test.go`)
- Go quality gates (per-phase minimum): `go vet ./backend/...`, `go build ./backend/...`, `gofumpt -d .`
- Frontend test framework: Vitest (newly introduced in Phase 4, explicitly approved by user)
- E2E: Playwright (existing 6 scripts, extended in Phase 6)
- Evidence: .omo/evidence/task-<N>-project-control-system.<ext>
- Go build gate: `go build ./backend/...` (must pass with zero errors)
- Frontend build gate: `npx vite build --emptyOutDir=false` (must pass)
- Systemd: Backend changes require `sudo systemctl restart datagov-api`; frontend requires `sudo systemctl restart datagov-frontend`

## Execution strategy

### Parallel execution waves

> Target 5-8 todos per wave. Fewer than 3 (except the final) means you under-split.

- Wave 1 (Phase 1): Fix broken — 7 todos, all sequential (dependencies chain)
- Wave 2 (Phase 2): Create module packages — 6 todos, parallelizable after module creation
- Wave 3 (Phase 2): Extract inline handlers — 5 todos, sequential per module
- Wave 4 (Phase 3): Complete backend CRUD (quality/security/standard) — 7 todos, parallel within module
- Wave 5 (Phase 3): Fill misc backend gaps — 6 todos, fully parallel
- Wave 6 (Phase 4): Frontend hardening — 8 todos, fully parallel
- Wave 7 (Phase 5): Test infrastructure — 7 todos, parallel after CI fixes
- Wave 8 (Phase 6): Polish & ship — 7 todos, mostly sequential

### Dependency matrix

| Todo                           | Depends on   | Blocks  | Can parallelize with |
| ------------------------------ | ------------ | ------- | -------------------- |
| 1.1 Fix metadata test          | —            | 1.2     | —                    |
| 1.2 Fix balancer test          | 1.1          | 1.3     | —                    |
| 1.3 Fix CI frontend-lint       | 1.2          | 1.7     | —                    |
| 1.4 Fix CI e2e-tests           | 1.2          | 1.7     | 1.3                  |
| 1.5 Verify approvals wiring    | 1.2          | 1.7     | 1.3, 1.4             |
| 1.6 Fix migration 000015       | 1.2          | 1.7     | 1.3-1.5              |
| 1.7 Final Phase 1 gate         | 1.3-1.6      | Phase 2 | —                    |
| 2.1 Create quality module      | Phase 1      | 2.4     | 2.2, 2.3             |
| 2.2 Create security module     | Phase 1      | 2.5     | 2.1, 2.3             |
| 2.3 Create standard module     | Phase 1      | 2.6     | 2.1, 2.2             |
| 2.4 Extract quality handlers   | 2.1          | 2.7     | —                    |
| 2.5 Extract security handlers  | 2.2          | 2.7     | 2.4                  |
| 2.6 Extract standard handlers  | 2.3          | 2.7     | 2.4, 2.5             |
| 2.7 Clean server.go routes     | 2.4-2.6, 2.9 | 2.10    | —                    |
| 2.8 Create service module stub | Phase 1      | 2.10    | 2.4-2.7, 2.9         |
| 2.9 Extract task-orch handlers | Phase 1      | 2.7     | 2.4-2.6              |
| 2.10 Phase 2 gate              | 2.7-2.9      | Phase 3 | —                    |
| 3.x Backend CRUD               | Phase 2      | Phase 4 | Within wave 4/5      |
| 4.x Frontend hardening         | Phase 3      | Phase 5 | Within wave 6        |
| 5.x Test infrastructure        | Phase 4      | Phase 6 | Within wave 7        |
| 6.x Polish                     | Phase 5      | —       | Within wave 8        |

## Todos

> Implementation + Test = ONE todo. Never separate.

<!-- APPEND TASK BATCHES BELOW THIS LINE WITH edit/apply_patch - never rewrite the headers above. -->

### Wave 1 — Phase 1: Fix Foundation (7 todos)

- [x] 1.1 Fix metadata test build error (`instances` unused + `t` shadowing)
      What to do / Must NOT do: In `backend/internal/modules/metadata/supported_types_test.go`, remove the unused `instances` variable declaration at line 119 (but keep the loop that populates `supported`), and rename the range variable `t` at line 137 to avoid shadowing the `*testing.T` parameter `t`. Do NOT change any test logic or assertions. Do NOT touch production code.
      Parallelization: Wave 1 | Blocked by: — | Blocks: 1.2
      References: `backend/internal/modules/metadata/supported_types_test.go:119` (unused `instances`), `backend/internal/modules/metadata/supported_types_test.go:137-139` (`t` range variable shadows `*testing.T`)
      Acceptance criteria: `go test ./backend/internal/modules/metadata/` exits 0 with no build errors
      QA scenarios: Happy: `go test -v ./backend/internal/modules/metadata/` shows all tests pass. Failure: before fix, `go test ./backend/internal/modules/metadata/` exits non-zero with "instances declared and not used" and "t.Errorf undefined". Evidence: .omo/evidence/task-1-1-project-control-system.txt
      Commit: Y | fix: 🐛 修复 metadata 测试构建错误

- [x] 1.2 Fix balancer test panic (`TestRotate_NegativeOffset`)
      What to do / Must NOT do: In `backend/internal/platform/drift/balancer/policy_test.go`, fix the `TestRotate_NegativeOffset` test so it no longer panics with index out of range [-1]. Root cause: `normalizeOffset(-1, 0)` returns -1 when `n=0`, causing `rotate` to access a negative slice index. Either: (a) fix `normalizeOffset` to clamp negative values to 0 when `n=0`, OR (b) add a guard in `rotate` in `round_robin.go:66` to handle the empty slice case. Do NOT change the test's intent or other test cases.
      Parallelization: Wave 1 | Blocked by: 1.1 | Blocks: 1.3
      References: `backend/internal/platform/drift/balancer/policy_test.go` (TestRotate_NegativeOffset), `backend/internal/platform/drift/balancer/round_robin.go:66` (rotate function)
      Acceptance criteria: `go test ./backend/internal/platform/drift/balancer/` exits 0 with all tests passing, including TestRotate_NegativeOffset
      QA scenarios: Happy: `go test -v -run TestRotate_NegativeOffset ./backend/internal/platform/drift/balancer/` shows PASS. Failure: before fix, `go test -run TestRotate_NegativeOffset ./backend/internal/platform/drift/balancer/` panics with "index out of range [-1]". Evidence: .omo/evidence/task-1-2-project-control-system.txt
      Commit: Y | fix: 🐛 修复负载均衡器负数偏移量越界

- [x] 1.3 Fix CI frontend-lint job (add `npx tsc --noEmit`)
      What to do / Must NOT do: In `.github/workflows/ci.yml`, modify the `frontend-lint` job to add a `npx tsc --noEmit` step after `npm ci`. The job currently only runs `npm ci` (installs deps) and does zero checking. Also add `npx vite build --emptyOutDir=false` as a type-check adjunct. Do NOT change any other CI job. Do NOT make this job block PRs if tsc has pre-existing errors — use `continue-on-error: true` initially, with a comment noting it should be hardened later.
      Parallelization: Wave 1 | Blocked by: 1.2 | Blocks: 1.7
      References: `.github/workflows/ci.yml` (frontend-lint job)
      Acceptance criteria: CI config file parses as valid YAML, frontend-lint job includes tsc step
      QA scenarios: Happy: `npx tsc --noEmit` runs in the job definition. Failure: before fix, frontend-lint job is effectively a no-op. Evidence: .omo/evidence/task-1-3-project-control-system.txt (diff of ci.yml)
      Commit: Y | fix: 🐛 修复 CI frontend-lint 空跑问题

- [x] 1.4 Fix CI e2e-tests job (make auto-trigger or document reason)
      What to do / Must NOT do: In `.github/workflows/ci.yml`, change the `e2e-tests` job from `workflow_dispatch` (manual only) to also trigger on `pull_request` to `main` branch. If there's a deliberate reason to keep it manual (e.g., PostgreSQL service container cost), document it in a comment in the YAML instead. Do NOT change the job's actual test steps.
      Parallelization: Wave 1 | Blocked by: 1.2 | Blocks: 1.7 | Can parallelize with: 1.3, 1.5, 1.6
      References: `.github/workflows/ci.yml` (e2e-tests job trigger section)
      Acceptance criteria: e2e-tests job triggers on either `pull_request` to main or has a documented reason for manual-only
      QA scenarios: Happy: before fix, job only triggers on `workflow_dispatch`; after fix, includes `pull_request` trigger. Evidence: .omo/evidence/task-1-4-project-control-system.txt
      Commit: Y | fix: 🐛 修复 CI E2E 仅手动触发

- [x] 1.5 Verify and fix approvals route wiring in server.go
      What to do / Must NOT do: Read `backend/internal/platform/server/server.go` `New()` function (around line 65-165) and check if the `/api/v1/approvals/` route group is registered in the mux. The approvals handler file exists (`approvals.go`) and the service module exists (`modules/approvals/`), but it's unclear if routes are wired. If missing: add `mux.HandleFunc("GET /api/v1/approvals", server.handleListApprovals)` and related routes. If present: confirm and move on. Do NOT add new routes beyond what the frontend already calls.
      Parallelization: Wave 1 | Blocked by: 1.2 | Blocks: 1.7 | Can parallelize with: 1.3, 1.4, 1.6
      References: `backend/internal/platform/server/server.go:65-165` (route registration), `backend/internal/platform/server/approvals.go` (handler implementations), `src/services/api.ts` (fetchApprovals, processApproval)
      Acceptance criteria: All approvals routes from `api.ts` have corresponding route registrations in server.go, OR are confirmed already registered
      QA scenarios: Happy: curl `GET /api/v1/approvals` returns 200 (not 404). Failure: curl returns 404 with no matching route. Evidence: .omo/evidence/task-1-5-project-control-system.txt
      Commit: Y | fix: 🐛 修复审批路由未注册问题

- [x] 1.6 Fix missing migration 000015 numbering
      What to do / Must NOT do: Check if migration 000015 actually exists under a different name in `backend/migrations/`. If missing entirely, create a no-op placeholder migration `000015_placeholder.sql` with a comment explaining the gap. If found under wrong name, rename to `000015_*.sql`. Do NOT create any new database tables or alter existing ones.
      Parallelization: Wave 1 | Blocked by: 1.2 | Blocks: 1.7 | Can parallelize with: 1.3-1.5
      References: `backend/migrations/` directory listing (000014 → 000016 jump)
      Acceptance criteria: Migration sequence is continuous (000001 through 000019 with no gaps) or gap is documented
      QA scenarios: Happy: `ls backend/migrations/ | sort` shows no gap between 000014 and 000016. Evidence: .omo/evidence/task-1-6-project-control-system.txt
      Commit: Y | chore: 🔧 修复迁移编号 000015 缺失

- [x] 1.7 Phase 1 gate: Run full Go test + build verification
      What to do / Must NOT do: After all Phase 1 todos complete, run `go test ./backend/...` and `go build ./backend/...` AND `npx vite build --emptyOutDir=false`. Confirm ALL pass with zero errors. Do NOT proceed to Phase 2 until all three commands exit 0.
      Parallelization: Wave 1 | Blocked by: 1.3, 1.4, 1.5, 1.6 | Blocks: Phase 2
      References: `backend/` (Go project root), `package.json` (vite build script)
      Acceptance criteria: `go test ./backend/...` exit 0, `go build ./backend/...` exit 0, `npx vite build --emptyOutDir=false` exit 0
      QA scenarios: Happy: all three commands exit 0. Failure: any command exits non-zero — do NOT proceed. Evidence: .omo/evidence/task-1-7-project-control-system.txt
      Commit: N (cumulative gate check, no new code)

### Wave 2 — Phase 2: Create Module Packages (6 todos)

- [x] 2.1 Create `modules/quality/` package with service struct
      What to do / Must NOT do: Create directory `backend/internal/modules/quality/` and file `service.go` containing a `Service` struct with a `*pgxpool.Pool` DB field. Define all row types from migration 000016 (qualityRuleRow, qualityTemplateRow, qualityCheckBatchRow, qualityCheckIssueRow, qualityMonitorAlertRow, qualityReportRow, qualityMetricRow). Add a `New(pool *pgxpool.Pool) *Service` constructor. Follow the EXACT pattern of `modules/metadata/service.go` (struct shape, package naming, import style). Do NOT implement any handler logic yet — just the service shell and row types.
      Parallelization: Wave 2 | Blocked by: Phase 1 gate | Blocks: 2.4 | Can parallelize with: 2.2, 2.3
      References: `backend/internal/modules/metadata/datasource.go` (service struct pattern), `backend/internal/platform/server/server.go:1689-2190` (quality handler row types), `backend/migrations/000016_add_quality_tables.sql` (table schemas)
      Acceptance criteria: `go build ./backend/...` passes with new quality package; `Service` struct has DB pool; all row types defined with correct struct tags
      QA scenarios: Happy: `go build ./backend/...` exit 0. Failure: build error due to missing types or imports. Evidence: .omo/evidence/task-2-1-project-control-system.txt
      Commit: (commit TBD) — refactor: ♻️ 创建 quality 模块包骨架

- [x] 2.2 Create `modules/security/` package with service struct
      What to do / Must NOT do: Create directory `backend/internal/modules/security/` and file `service.go` with `Service` struct. Define all row types from migration 000017. Follow same pattern as 2.1. Do NOT implement handler logic.
      Parallelization: Wave 2 | Blocked by: Phase 1 gate | Blocks: 2.5 | Can parallelize with: 2.1, 2.3
      References: `backend/internal/platform/server/server.go:2213-2860` (security handler row types), `backend/migrations/000017_add_security_tables.sql`
      Acceptance criteria: `go build ./backend/...` passes with new security package
      QA scenarios: Happy: build passes. Failure: build error. Evidence: .omo/evidence/task-2-2-project-control-system.txt
      Commit: (commit TBD) — refactor: ♻️ 创建 security 模块包骨架

- [x] 2.3 Create `modules/standard/` package with service struct
      What to do / Must NOT do: Create directory `backend/internal/modules/standard/` and file `service.go` with `Service` struct. Define all row types from migration 000018. Follow same pattern. Do NOT implement handler logic.
      Parallelization: Wave 2 | Blocked by: Phase 1 gate | Blocks: 2.6 | Can parallelize with: 2.1, 2.2
      References: `backend/internal/platform/server/server.go:2864-3310` (standard handler row types), `backend/migrations/000018_add_standard_tables.sql`
      Acceptance criteria: `go build ./backend/...` passes with new standard package
      QA scenarios: Happy: build passes. Failure: build error. Evidence: .omo/evidence/task-2-3-project-control-system.txt
      Commit: (commit TBD) — refactor: ♻️ 创建 standard 模块包骨架

- [x] 2.4 Extract quality handlers from server.go → `platform/server/quality.go`
      What to do / Must NOT do: Move ALL quality handler functions (lines 1689-2190 in server.go) into a new file `backend/internal/platform/server/quality.go`. Each handler should be converted from `func (server *Server) handleXxx` to a method on the quality Service: `func (s *Service) HandleXxx(w, r)`. The server.go handler methods become thin proxies: `server.quality.HandleListQualityRules(w, r)`. Import the quality module in server.go. Do NOT change any handler logic — pure extraction.
      Parallelization: Wave 2 | Blocked by: 2.1 | Blocks: 2.7
      References: `backend/internal/platform/server/server.go:1689-2190` (quality handlers source), `backend/internal/platform/server/metadata.go` (example of handler file pattern)
      Acceptance criteria: All quality routes still respond identically after extraction; `go build ./backend/...` passes
      QA scenarios: Happy: `go build ./backend/...` exit 0, curl all quality endpoints return same data. Failure: any quality endpoint returns 404 or 500. Evidence: .omo/evidence/task-2-4-project-control-system.txt
      Commit: Y | refactor: ♻️ 提取 quality handler 到独立文件

- [x] 2.5 Extract security handlers from server.go → `platform/server/security.go`
      What to do / Must NOT do: Move ALL security handler functions (lines 2213-2860 in server.go) into `backend/internal/platform/server/security.go`. Follow same proxy pattern as 2.4. Do NOT change handler logic.
      Parallelization: Wave 2 | Blocked by: 2.2 | Blocks: 2.7 | Can parallelize with: 2.4, 2.6
      References: `backend/internal/platform/server/server.go:2213-2860` (security handlers source)
      Acceptance criteria: All security routes respond identically; `go build ./backend/...` passes
      QA scenarios: Happy: curl all security endpoints return same data. Evidence: .omo/evidence/task-2-5-project-control-system.txt
      Commit: Y | refactor: ♻️ 提取 security handler 到独立文件

- [x] 2.6 Extract standard handlers from server.go → `platform/server/standard.go`
      What to do / Must NOT do: Move ALL standard handler functions (lines 2864-3310+) into `backend/internal/platform/server/standard.go`. Follow same proxy pattern. Do NOT change handler logic.
      Parallelization: Wave 2 | Blocked by: 2.3 | Blocks: 2.7 | Can parallelize with: 2.4, 2.5
      References: `backend/internal/platform/server/server.go:2864-3310` (standard handlers source)
      Acceptance criteria: All standard routes respond identically; `go build ./backend/...` passes
      QA scenarios: Happy: curl all standard endpoints return same data. Evidence: .omo/evidence/task-2-6-project-control-system.txt
      Commit: Y | refactor: ♻️ 提取 standard handler 到独立文件

### Wave 3 — Phase 2 continued: Clean up + Stub (5 todos)

- [x] 2.7 Clean server.go route registration and dependencies
      What to do / Must NOT do: In `backend/internal/platform/server/server.go`, update the `Dependencies` struct to include `Quality *quality.Service`, `Security *security.Service`, `Standard *standard.Service` fields. Update `New()` to instantiate them. Verify the route registration section still registers all routes via the proxy methods. Server.go should now be substantially smaller (target: < 500 lines excluding route registration). Do NOT delete any routes — every existing route must still work.
      Parallelization: Wave 3 | Blocked by: 2.4, 2.5, 2.6, 2.9 | Blocks: 2.10
      References: `backend/internal/platform/server/server.go` (Dependencies struct + New() function + route registration)
      Acceptance criteria: `go build ./backend/...` passes; `wc -l server.go` shows significant reduction; all 80+ routes still registered
      QA scenarios: Happy: `go build ./backend/...` exit 0, `grep -c "HandleFunc\|Handle(" server.go` shows all original routes. Failure: any route returns 404. Evidence: .omo/evidence/task-2-7-project-control-system.txt
      Commit: Y | refactor: ♻️ 清理 server.go 路由注册和依赖注入

- [x] 2.8 Create `modules/service/` stub package with inline handlers
      What to do / Must NOT do: Create directory `backend/internal/modules/service/` with `service.go` (struct + row types for data_service_apis, data_shares) and handler file `backend/internal/platform/server/service.go` with inline handlers returning hardcoded data (matching quality report trends pattern: use `httpx.Success(w, []map[string]any{...})` with realistic Chinese data). Register routes in server.go under `/api/v1/service/`. Create migration `000020_service_stub.sql` with two tables. Do NOT build a full production service module — this is a stub to unblock the frontend.
      Parallelization: Wave 3 | Blocked by: Phase 1 gate | Blocks: 2.10 | Can parallelize with: 2.4-2.7
      References: `src/pages/service/DataServiceApi.tsx` (API calls: fetchServiceApis, createServiceApi, updateServiceApiStatus), `src/pages/service/DataSharing.tsx` (API calls: fetchShares, createShare), `backend/internal/platform/server/server.go:2033-2074` (hardcoded data pattern example)
      Acceptance criteria: Frontend DataServiceApi and DataSharing pages load data (not 404); `go build ./backend/...` passes; migration created
      QA scenarios: Happy: curl `/api/v1/service/apis` returns JSON array, curl `/api/v1/service/shares` returns JSON array. Failure: 404 or empty response. Evidence: .omo/evidence/task-2-8-project-control-system.txt
      Commit: Y | feat: ✨ 创建 service 模块 stub

- [x] 2.9 Extract task-orchestration handlers from system_phase2.go
      What to do / Must NOT do: Move task-orchestration related handlers from `system_phase2.go` into either: (a) `development.go` (if task-orch logically belongs to development module), or (b) a new `platform/server/tasks.go` file. Create corresponding row types. Follow same extraction pattern as 2.4-2.6. Do NOT change handler logic.
      Parallelization: Wave 3 | Blocked by: Phase 1 gate | Blocks: 2.10 | Can parallelize with: 2.4-2.6
      References: `backend/internal/platform/server/system_phase2.go` (task-orch handlers), `backend/migrations/000014_add_task_tables.sql`
      Acceptance criteria: `go build ./backend/...` passes; task-orch routes respond identically; system_phase2.go no longer contains task handlers
      QA scenarios: Happy: curl task-orch endpoints return same data as before. Evidence: .omo/evidence/task-2-9-project-control-system.txt
      Commit: Y | refactor: ♻️ 提取任务编排 handler

- [x] 2.10 Phase 2 gate: Full integration test
      What to do / Must NOT do: After all Phase 2 todos complete: (1) `go test ./backend/...` exit 0, (2) `go build ./backend/...` exit 0, (3) `npx vite build --emptyOutDir=false` exit 0, (4) `bash tests/smoke.sh` (or curl all 13 API prefixes: auth, health, metadata, assets, business-domains, development, ai, approvals, iam, system, home, quality, security, standard, service). Server.go line count must be under 500 (excluding route registration). Do NOT proceed if any check fails.
      Parallelization: Wave 3 | Blocked by: 2.7, 2.8, 2.9 | Blocks: Phase 3
      References: `backend/internal/platform/server/server.go` (target < 500 lines), `vite.config.ts` (API proxy paths)
      Acceptance criteria: All 4 checks pass; server.go < 500 lines
      QA scenarios: Happy: all commands exit 0, server.go passes line count check. Evidence: .omo/evidence/task-2-10-project-control-system.txt
      Commit: N (gate check)

### Wave 4 — Phase 3: Backend CRUD Completeness (7 todos)

- [ ] 3.1 Complete quality analytics: replace hardcoded data with real DB queries
      What to do / Must NOT do: In `quality.go`, replace the hardcoded `httpx.Success(w, []map[string]any{...})` in these handlers with real DB queries: `handleQualityReportTrends` (line 2033), `handleQualityReportDomains` (line 2044), `handleQualityReportIssues` (line 2055), `handleQualityReportRemediation` (line 2066), `handleQualityMonitorTrends` (line 1930). Query `quality_check_issues` and `quality_reports` tables with GROUP BY. The `handleQualityReportOverview` (line 2020) already has some real queries — fix the hardcoded `domainCount`, `complianceRate`, `thisMonthReports` fields to be real. Do NOT change the response shape — frontend expects these exact JSON keys.
      Parallelization: Wave 4 | Blocked by: Phase 2 gate | Blocks: — | Can parallelize with: 3.2
      References: `backend/internal/platform/server/quality.go` (extracted in 2.4), `backend/migrations/000016_add_quality_tables.sql` (table schemas for JOIN queries)
      Acceptance criteria: All quality analytics endpoints return data computed from DB queries, not hardcoded arrays; response shape matches frontend expectations
      QA scenarios: Happy: insert test data into quality tables, call endpoints, verify computed data matches. Failure: hardcoded data still present (grep for hardcoded Chinese strings in quality.go). Evidence: .omo/evidence/task-3-1-project-control-system.txt
      Commit: Y | feat: ✨ 质量分析数据替换为真实 DB 查询

- [ ] 3.2 Complete security analytics: replace hardcoded data with real DB queries
      What to do / Must NOT do: In `security.go`, replace the hardcoded `handleSecurityLevelDistribution` (line 2228) with a real query grouped by `level` from `security_level_assets`. Add the missing `highLevelCount`, `mediumLevelCount`, `lowLevelCount` fields in `handleSecurityLevelOverview` (line 2213). Do NOT change response shape.
      Parallelization: Wave 4 | Blocked by: Phase 2 gate | Blocks: — | Can parallelize with: 3.1
      References: `backend/internal/platform/server/security.go`, `backend/migrations/000017_add_security_tables.sql`
      Acceptance criteria: Security level distribution and overview return DB-computed data
      QA scenarios: Happy: insert test security_level_assets with different levels, call endpoints, verify counts match. Evidence: .omo/evidence/task-3-2-project-control-system.txt
      Commit: Y | feat: ✨ 安全分析数据替换为真实 DB 查询

- [ ] 3.3 Add missing CRUD routes for quality reports and metrics
      What to do / Must NOT do: Add PUT/DELETE routes for quality reports (`PUT /api/v1/quality/reports/{id}`, `DELETE /api/v1/quality/reports/{id}`) and metrics (`PUT /api/v1/quality/metrics/{id}`, `DELETE /api/v1/quality/metrics/{id}`). Follow existing CRUD pattern from `handleCreateQualityRule`. Do NOT add new tables or migrations.
      Parallelization: Wave 4 | Blocked by: Phase 2 gate | Blocks: — | Can parallelize with: 3.4
      References: `backend/internal/platform/server/quality.go:2098-2150` (create report handler), `backend/internal/platform/server/quality.go:2174-` (create metric handler), `src/services/api.ts` (updateQualityReport, deleteQualityReport etc. if they exist)
      Acceptance criteria: PUT and DELETE endpoints exist for reports and metrics; update/delete test data via curl returns correct responses
      QA scenarios: Happy: curl PUT updates a report name, curl DELETE removes a report. Failure: 404 or 405. Evidence: .omo/evidence/task-3-3-project-control-system.txt
      Commit: Y | feat: ✨ 补全质量报告和指标 CRUD 路由

- [ ] 3.4 Add missing CRUD routes for security (scan tasks, findings, mask rules)
      What to do / Must NOT do: Add full CRUD routes for `sensitive_scan_tasks`, `sensitive_scan_results`, and `data_mask_rules`. Currently only list endpoints exist. Add POST/PUT/DELETE for each. Follow existing pattern. Do NOT add new tables.
      Parallelization: Wave 4 | Blocked by: Phase 2 gate | Blocks: — | Can parallelize with: 3.3, 3.5
      References: `backend/internal/platform/server/security.go` (existing list handlers), `backend/migrations/000017_add_security_tables.sql`
      Acceptance criteria: Full CRUD exists for scan tasks, scan results, and mask rules
      QA scenarios: Happy: curl POST creates a scan task, curl PUT updates status, curl DELETE removes. Evidence: .omo/evidence/task-3-4-project-control-system.txt
      Commit: Y | feat: ✨ 补全安全模块 CRUD 路由

- [ ] 3.5 Add missing standard module routes (evaluation export, mapping rescan, code clone)
      What to do / Must NOT do: Complete the partially implemented handlers: `handleExportStandardEvaluation` (line 3112 — currently empty), `handleRescanStandardMappings` (line 3063 — currently empty), `handleCloneCodeSet` (line 3219 — currently empty). Implement real logic: export returns CSV/JSON, rescan re-runs mapping comparison, clone deep-copies a code set. Do NOT add new tables.
      Parallelization: Wave 4 | Blocked by: Phase 2 gate | Blocks: — | Can parallelize with: 3.4
      References: `backend/internal/platform/server/standard.go:3112` (export handler), `:3063` (rescan handler), `:3219` (clone handler)
      Acceptance criteria: export returns valid CSV/JSON; rescan creates new mapping records; clone creates a copied code set with new ID
      QA scenarios: Happy: curl export returns file download, curl rescan triggers comparison, curl clone creates new code set. Failure: empty response or 500. Evidence: .omo/evidence/task-3-5-project-control-system.txt
      Commit: Y | feat: ✨ 补全标准模块缺失功能

- [ ] 3.6 Add frontend-facing quality/security/standard routes missing from api.ts
      What to do / Must NOT do: Audit `src/services/api.ts` for quality, security, and standard service functions. If any function calls a route that doesn't exist in the backend, either: (a) add the backend route, or (b) if the frontend function is unused, remove it. Cross-reference: grep each `fetchXxx` in api.ts against the route registration in server.go. Do NOT add routes the frontend doesn't call.
      Parallelization: Wave 4 | Blocked by: Phase 2 gate | Blocks: — | Can parallelize with: 3.7
      References: `src/services/api.ts` (all service functions), `backend/internal/platform/server/server.go` (all route registrations)
      Acceptance criteria: Every `fetchXxx` in api.ts maps to a registered route; zero 404 responses
      QA scenarios: Happy: for each fetchXxx function, the corresponding curl call returns 200. Failure: any route returns 404. Evidence: .omo/evidence/task-3-6-project-control-system.txt
      Commit: Y | fix: 🐛 补全前后端路由对齐

- [ ] 3.7 Phase 3 gate: API smoke test all 15 modules
      What to do / Must NOT do: Run a curl-based smoke test hitting every API prefix: auth (login, me), health, metadata (datasources), assets (domains, tables), business-domains, development (scripts), ai (capabilities), approvals, iam (system/users, roles), home (governance), quality (rules, reports), security (level-rules), standard (definitions), service (apis, shares). Each must return 200 with valid JSON. Also run `go test ./backend/...` and `npx vite build`. Do NOT proceed if any endpoint returns non-200.
      Parallelization: Wave 4 | Blocked by: 3.1-3.6 | Blocks: Phase 4
      References: `vite.config.ts` (all proxy paths), `src/services/api.ts` (all fetch functions)
      Acceptance criteria: All 15 module prefixes return 200 for at least one endpoint each
      QA scenarios: Happy: smoke script exits 0. Failure: any endpoint returns 4xx or 5xx. Evidence: .omo/evidence/task-3-7-project-control-system.txt
      Commit: N (gate check)

### Wave 5 — Phase 3 continued: Misc Backend Gaps (5 todos)

- [ ] 3.8 Add ai_prompt_templates CRUD routes
      What to do / Must NOT do: In `backend/internal/platform/server/ai.go`, add list/create/update/delete handlers for `ai_prompt_templates` table. The table already exists (migration 000005) and the Go struct `AIPromptTemplate` exists in `modules/ai/service.go`. Follow the exact pattern of existing AI handlers. Register routes under `/api/v1/ai/prompt-templates`. Do NOT create new tables.
      Parallelization: Wave 5 | Blocked by: Phase 2 gate | Blocks: — | Can parallelize with: 3.9-3.12
      References: `backend/internal/modules/ai/service.go` (AIPromptTemplate struct), `backend/migrations/000005_ai_production_hardening.sql`, `backend/internal/platform/server/ai.go` (existing handler pattern)
      Acceptance criteria: Full CRUD exists for prompt templates; curl POST/GET/PUT/DELETE all work
      QA scenarios: Happy: curl POST creates template, GET lists it, PUT updates, DELETE removes. Failure: 404. Evidence: .omo/evidence/task-3-8-project-control-system.txt
      Commit: Y | feat: ✨ 添加 AI 提示模板 CRUD 路由

- [ ] 3.9 Add ai_quota_policies CRUD routes
      What to do / Must NOT do: Same as 3.8 but for `ai_quota_policies` table. Register under `/api/v1/ai/quota-policies`.
      Parallelization: Wave 5 | Blocked by: Phase 2 gate | Blocks: — | Can parallelize with: 3.8, 3.10-3.12
      References: `backend/internal/modules/ai/service.go` (AIQuotaPolicy struct), `backend/internal/platform/server/ai.go`
      Acceptance criteria: Full CRUD for quota policies
      QA scenarios: Happy: curl CRUD operations all work. Evidence: .omo/evidence/task-3-9-project-control-system.txt
      Commit: Y | feat: ✨ 添加 AI 配额策略 CRUD 路由

- [ ] 3.10 Add asset_columns nested route
      What to do / Must NOT do: Add route `GET /api/v1/assets/tables/{tableId}/columns` that returns columns for a specific table. The `ListAssetColumns` function already exists in `modules/assets/service.go`. Register route in server.go and add handler in `assets.go`. Do NOT duplicate existing logic.
      Parallelization: Wave 5 | Blocked by: Phase 2 gate | Blocks: — | Can parallelize with: 3.8, 3.9, 3.11, 3.12
      References: `backend/internal/modules/assets/service.go` (ListAssetColumns), `backend/internal/platform/server/assets.go`
      Acceptance criteria: curl `GET /api/v1/assets/tables/{id}/columns` returns column list filtered by table ID
      QA scenarios: Happy: curl returns filtered columns. Failure: 404 or returns all columns unfiltered. Evidence: .omo/evidence/task-3-10-project-control-system.txt
      Commit: Y | feat: ✨ 添加资产列嵌套路由

- [ ] 3.11 Add iam risk account and risk role management routes
      What to do / Must NOT do: Add list/get/update routes for `iam_user_risk_accounts` and `iam_role_risks`. Currently these are only accessible via aggregate `listSystemUsers` and `listRoleRisks` endpoints. Add individual GET by ID and PUT to update risk status. Follow existing IAM handler pattern. Do NOT add DELETE (risks should be resolved, not deleted).
      Parallelization: Wave 5 | Blocked by: Phase 2 gate | Blocks: — | Can parallelize with: 3.8-3.10, 3.12
      References: `backend/internal/modules/iam/system.go` (RiskAccount, RoleRisk types), `backend/internal/platform/server/system.go` (existing IAM handlers)
      Acceptance criteria: GET and PUT endpoints exist for individual risk accounts and risk roles
      QA scenarios: Happy: curl GET returns single risk account, PUT updates status. Failure: 404. Evidence: .omo/evidence/task-3-11-project-control-system.txt
      Commit: Y | feat: ✨ 添加 IAM 风险账号和角色管理路由

- [ ] 3.12 Add notification template management routes
      What to do / Must NOT do: Add CRUD routes for notification templates under `/api/v1/system/notifications/templates`. The `system_notification_templates` table exists (migration 000008) with Go types in `modules/system/service.go`. Follow existing system handler pattern. Do NOT add new tables.
      Parallelization: Wave 5 | Blocked by: Phase 2 gate | Blocks: — | Can parallelize with: 3.8-3.11
      References: `backend/internal/modules/system/service.go` (NotificationTemplate type), `backend/internal/platform/server/system.go`
      Acceptance criteria: Full CRUD for notification templates
      QA scenarios: Happy: curl CRUD operations all work. Evidence: .omo/evidence/task-3-13-project-control-system.txt
      Commit: Y | feat: ✨ 添加通知模板管理路由

### Wave 6 — Phase 4: Frontend Hardening (8 todos)

- [ ] 4.1 Remove `as any` from MetadataModel.tsx (8 occurrences)
      What to do / Must NOT do: In `src/pages/metadata/MetadataModel.tsx`, replace all 8 `as any` casts with proper TypeScript types. The casts are on: form field `type` conversion, `layer` conversion, filter click callbacks (`setModelType`, `setImportFormat`, `setNewModelType`, `setCreateMethod`), and select onChange events. Define proper union types where needed. Do NOT change any runtime behavior. Do NOT introduce `@ts-ignore`. The tsconfig strict mode must still pass.
      Parallelization: Wave 6 | Blocked by: Phase 3 gate | Blocks: — | Can parallelize with: 4.2-4.8
      References: `src/pages/metadata/MetadataModel.tsx` (8 as any locations — grep for `as any`), `tsconfig.json` (strict: true)
      Acceptance criteria: Zero `as any` in MetadataModel.tsx; `npx tsc --noEmit` passes; no visual regression
      QA scenarios: Happy: grep `as any` in file returns zero matches, tsc passes. Failure: as any still present or tsc errors. Evidence: .omo/evidence/task-4-1-project-control-system.txt
      Commit: Y | fix: 🐛 移除 MetadataModel 中 8 处 as any

- [ ] 4.2 Remove `as any` from StandardDef.tsx, StandardMap.tsx, CodeManage.tsx
      What to do / Must NOT do: In each file, replace the single `as any` cast on `setSelectedStatus(s.id as any)` or `setCodeSetForm({ ...codeSetForm, type: e.target.value as any })` with proper types. Follow same approach as 4.1. Do NOT change runtime behavior.
      Parallelization: Wave 6 | Blocked by: Phase 3 gate | Blocks: — | Can parallelize with: 4.1, 4.3-4.8
      References: `src/pages/standard/StandardDef.tsx` (1 as any), `src/pages/standard/StandardMap.tsx` (1 as any), `src/pages/standard/CodeManage.tsx` (1 as any)
      Acceptance criteria: Zero `as any` in all three files; tsc passes
      QA scenarios: Happy: grep returns zero matches across all three files. Evidence: .omo/evidence/task-4-2-project-control-system.txt
      Commit: Y | fix: 🐛 移除标准模块 3 处 as any

- [ ] 4.3 Remove `as any` from DataModeling.tsx and InlineEdit.tsx
      What to do / Must NOT do: Same as 4.1/4.2 for the remaining two files. DataModeling.tsx: `layer: selectedLayerTab as any` cast. InlineEdit.tsx: internal component type cast.
      Parallelization: Wave 6 | Blocked by: Phase 3 gate | Blocks: — | Can parallelize with: 4.1, 4.2, 4.4-4.8
      References: `src/pages/development/DataModeling.tsx` (1 as any), `src/components/common/InlineEdit.tsx` (1 as any)
      Acceptance criteria: Zero `as any` in both files; tsc passes
      QA scenarios: Happy: grep returns zero matches. Evidence: .omo/evidence/task-4-3-project-control-system.txt
      Commit: Y | fix: 🐛 移除 DataModeling 和 InlineEdit 中 as any

- [ ] 4.4 Add register API and connect RegisterForm.tsx
      What to do / Must NOT do: In `src/services/api.ts`, add `registerUser(data: RegisterData): Promise<RegisterResponse>` function calling `/api/v1/auth/register`. Add types to `src/types/api.ts`. In `src/pages/auth/RegisterForm.tsx`, replace the simulated success with an actual `registerUser()` call, loading state during submission, and error handling via toast. Do NOT change the form UI or validation logic. Backend: add `POST /api/v1/auth/register` handler in `auth.go` using the existing IAM service pattern (create user, hash password with bcrypt).
      Parallelization: Wave 6 | Blocked by: Phase 3 gate | Blocks: — | Can parallelize with: 4.1-4.3, 4.5-4.8
      References: `src/pages/auth/RegisterForm.tsx` (simulated submit), `src/pages/auth/LoginForm.tsx` (real API call pattern to follow), `src/services/api.ts` (login function pattern), `backend/internal/platform/server/auth.go` (auth handler pattern)
      Acceptance criteria: RegisterForm calls real API; successful registration creates a user in DB; error shows toast
      QA scenarios: Happy: fill form, submit, user created, redirected to login. Failure: duplicate email shows error toast. Evidence: .omo/evidence/task-4-4-project-control-system.txt
      Commit: Y | feat: ✨ 接入注册 API

- [ ] 4.5 Add forgot/reset password API and connect ForgotPasswordForm.tsx
      What to do / Must NOT do: In `src/services/api.ts`, add `requestPasswordReset(email: string)` and `resetPassword(token: string, newPassword: string)` functions. Add types. In `src/pages/auth/ForgotPasswordForm.tsx`, replace simulated steps with real API calls. Backend: add `POST /api/v1/auth/forgot-password` and `POST /api/v1/auth/reset-password` handlers. Generate a reset token, store it, and validate on reset. Follow existing auth pattern.
      Parallelization: Wave 6 | Blocked by: Phase 3 gate | Blocks: — | Can parallelize with: 4.1-4.4, 4.6-4.8
      References: `src/pages/auth/ForgotPasswordForm.tsx` (4-step simulated wizard), `backend/internal/platform/server/auth.go`
      Acceptance criteria: ForgotPasswordForm calls real API; email step sends request, code step validates token, new password step resets
      QA scenarios: Happy: complete 4-step wizard, password reset in DB. Failure: invalid token shows error. Evidence: .omo/evidence/task-4-5-project-control-system.txt
      Commit: Y | feat: ✨ 接入忘记密码 API

- [ ] 4.6 Connect DataGovernancePanel to real API data
      What to do / Must NOT do: In `src/pages/dashboard/DataGovernancePanel.tsx`, replace the 6 hardcoded governance steps with data fetched from the governance overview API. The `fetchHomeGovernanceOverview()` function already exists in `api.ts` and is used by `GovernanceHome.tsx`. Reuse it. If the API response doesn't have per-step data, create a derived display from the lifecycle domains. Do NOT add a new API endpoint unless necessary — reuse existing.
      Parallelization: Wave 6 | Blocked by: Phase 3 gate | Blocks: — | Can parallelize with: 4.1-4.5, 4.7, 4.8
      References: `src/pages/dashboard/DataGovernancePanel.tsx` (hardcoded steps), `src/pages/home/GovernanceHome.tsx` (uses fetchHomeGovernanceOverview), `src/services/api.ts` (fetchHomeGovernanceOverview)
      Acceptance criteria: DataGovernancePanel renders data from API, not hardcoded; shows loading state; shows error state on API failure
      QA scenarios: Happy: panel renders with API data. Failure: API fails → shows error state (not blank). Evidence: .omo/evidence/task-4-6-project-control-system.txt
      Commit: Y | feat: ✨ 治理面板接入真实 API 数据

- [ ] 4.7 Set up Vitest and add frontend test infrastructure
      What to do / Must NOT do: Install Vitest as devDependency. Create `vitest.config.ts` with React plugin and jsdom environment. Add test scripts to `package.json`: `"test": "vitest run"`, `"test:watch": "vitest"`. Create `src/__tests__/` directory. Do NOT convert existing code to use testing patterns — just set up the infrastructure.
      Parallelization: Wave 6 | Blocked by: Phase 3 gate | Blocks: — | Can parallelize with: 4.1-4.6, 4.8
      References: `package.json` (existing scripts), `vite.config.ts` (existing config pattern)
      Acceptance criteria: `npx vitest run` executes (even with zero tests); vitest config is valid; package.json has test scripts
      QA scenarios: Happy: `npx vitest run` exits 0. Failure: config error prevents vitest from running. Evidence: .omo/evidence/task-4-7-project-control-system.txt
      Commit: Y | chore: 🔧 搭建 Vitest 前端测试基础设施

- [ ] 4.8 Phase 4 gate: Zero as any + frontend build + visual check
      What to do / Must NOT do: Run `grep -r "as any" src/` — must return zero matches. Run `npx tsc --noEmit` — must pass. Run `npx vite build --emptyOutDir=false` — must pass. Run all 3 thin pages (Register, ForgotPassword, GovernanceHome) and verify they load with real data, not simulated. Do NOT proceed if any check fails.
      Parallelization: Wave 6 | Blocked by: 4.1-4.7 | Blocks: Phase 5
      References: `src/` (all source files), `tsconfig.json`
      Acceptance criteria: Zero `as any` in src/; tsc passes; vite build passes; thin pages use real API
      QA scenarios: Happy: grep returns empty, tsc exit 0, build exit 0. Evidence: .omo/evidence/task-4-8-project-control-system.txt
      Commit: N (gate check)

### Wave 7 — Phase 5: Quality Infrastructure (7 todos)

- [ ] 5.1 Add Go integration tests for quality module
      What to do / Must NOT do: Create `backend/internal/modules/quality/service_test.go` with at least 5 test functions covering: create rule, list rules, update rule status, create report, list reports. Use a test database (either in-memory or a test PostgreSQL — if not available, use table-driven tests with mocked pgx). Follow the pattern from `metadata/supported_types_test.go`. Verify the tests PASS: `go test ./backend/internal/modules/quality/ -v`.
      Parallelization: Wave 7 | Blocked by: Phase 4 gate | Blocks: — | Can parallelize with: 5.2-5.5
      References: `backend/internal/modules/metadata/supported_types_test.go` (test pattern), `backend/internal/modules/quality/service.go` (functions to test)
      Acceptance criteria: `go test ./backend/internal/modules/quality/ -v` passes with ≥5 test functions
      QA scenarios: Happy: all quality tests pass. Failure: test build error or assertion failure. Evidence: .omo/evidence/task-5-1-project-control-system.txt
      Commit: Y | test: ✅ 添加 quality 模块集成测试

- [ ] 5.2 Add Go integration tests for security module
      What to do / Must NOT do: Same as 5.1 for security module. Test: create level rule, list rules, create scan task, list findings, update finding status.
      Parallelization: Wave 7 | Blocked by: Phase 4 gate | Blocks: — | Can parallelize with: 5.1, 5.3-5.5
      References: `backend/internal/modules/security/service.go`, `backend/internal/modules/metadata/supported_types_test.go`
      Acceptance criteria: `go test ./backend/internal/modules/security/ -v` passes with ≥5 test functions
      QA scenarios: Happy: all security tests pass. Evidence: .omo/evidence/task-5-2-project-control-system.txt
      Commit: Y | test: ✅ 添加 security 模块集成测试

- [ ] 5.3 Add Go integration tests for standard module
      What to do / Must NOT do: Same pattern for standard module. Test: create definition, list definitions, update definition status, create code set, list code values.
      Parallelization: Wave 7 | Blocked by: Phase 4 gate | Blocks: — | Can parallelize with: 5.1, 5.2, 5.4, 5.5
      References: `backend/internal/modules/standard/service.go`, `backend/internal/modules/metadata/supported_types_test.go`
      Acceptance criteria: `go test ./backend/internal/modules/standard/ -v` passes with ≥5 test functions
      QA scenarios: Happy: all standard tests pass. Evidence: .omo/evidence/task-5-3-project-control-system.txt
      Commit: Y | test: ✅ 添加 standard 模块集成测试

- [ ] 5.4 Add Go integration tests for service module
      What to do / Must NOT do: Same pattern for service module. Test: list APIs, create API, update API status, list shares, create share.
      Parallelization: Wave 7 | Blocked by: Phase 4 gate | Blocks: — | Can parallelize with: 5.1-5.3, 5.5
      References: `backend/internal/modules/service/service.go`, `backend/internal/modules/metadata/supported_types_test.go`
      Acceptance criteria: `go test ./backend/internal/modules/service/ -v` passes with ≥5 test functions
      QA scenarios: Happy: all service tests pass. Evidence: .omo/evidence/task-5-4-project-control-system.txt
      Commit: Y | test: ✅ 添加 service 模块集成测试

- [ ] 5.5 Add frontend component tests with Vitest
      What to do / Must NOT do: Create `src/__tests__/` and add at least 5 test files covering key components: `InlineEdit.test.tsx`, `KpiCard.test.tsx` (or equivalent common component), one page smoke test (renders without crash), one form validation test, one API mock test (using MSW or vi.mock). Follow Vitest + React Testing Library patterns. Do NOT test every component — focus on high-value tests.
      Parallelization: Wave 7 | Blocked by: Phase 4 gate | Blocks: — | Can parallelize with: 5.1-5.4
      References: `src/components/common/InlineEdit.tsx` (component to test), `src/__tests__/` (new directory), `vitest.config.ts` (created in 4.7)
      Acceptance criteria: `npx vitest run` passes with ≥5 test files and ≥10 test cases total
      QA scenarios: Happy: vitest exits 0 with all tests passing. Failure: any test fails or vitest cannot find tests. Evidence: .omo/evidence/task-5-5-project-control-system.txt
      Commit: Y | test: ✅ 添加前端组件测试

- [ ] 5.6 Harden CI pipeline (fix frontend-lint, auto e2e)
      What to do / Must NOT do: In `.github/workflows/ci.yml`, finalize the `frontend-lint` job: remove `continue-on-error: true` (added in 1.3), ensure `npx tsc --noEmit` is a hard gate. Finalize `e2e-tests`: ensure it runs on PR to main. Add a step to run `npm test` (vitest) in the frontend-build job after build. Do NOT change other jobs.
      Parallelization: Wave 7 | Blocked by: 5.5 | Blocks: 5.7 | Can parallelize with: —
      References: `.github/workflows/ci.yml` (all 4 jobs)
      Acceptance criteria: CI config has 4 hard-gate jobs: frontend-build (build + vitest), frontend-lint (tsc --noEmit), backend-test (go test), e2e-tests (playwright)
      QA scenarios: Happy: CI config validates as correct YAML, all 4 jobs have meaningful steps. Evidence: .omo/evidence/task-5-6-project-control-system.txt
      Commit: Y | ci: 🔧 硬化 CI 流水线

- [ ] 5.7 Phase 5 gate: Full test suite run
      What to do / Must NOT do: Run `go test ./backend/... -v` (all Go tests pass), `npx vitest run` (all frontend tests pass), `npm run e2e:core` (E2E smoke passes), `npx vite build --emptyOutDir=false` (build passes). All four must exit 0. Do NOT proceed if any fails.
      Parallelization: Wave 7 | Blocked by: 5.6 | Blocks: Phase 6
      Acceptance criteria: All 4 test/build commands exit 0; total Go test count ≥ 20; total Vitest test count ≥ 10
      QA scenarios: Happy: all commands exit 0. Failure: any non-zero exit. Evidence: .omo/evidence/task-5-7-project-control-system.txt
      Commit: N (gate check)

### Wave 8 — Phase 6: Polish & Ship (7 todos)

- [ ] 6.1 E2E hardening: add edge case scenarios
      What to do / Must NOT do: In `tests/e2e/`, add a new test file `tests/e2e/edge-cases.spec.mjs` covering: empty data states (new install with no data), error states (backend 500, network error), auth edge cases (expired token, invalid credentials), and navigation edge cases (deep link to non-existent route). Use existing Playwright patterns from `module-verify.spec.mjs`. Do NOT duplicate existing tests.
      Parallelization: Wave 8 | Blocked by: Phase 5 gate | Blocks: — | Can parallelize with: 6.2
      References: `tests/e2e/module-verify.spec.mjs` (test pattern), `tests/e2e/core-path.mjs` (simpler pattern)
      Acceptance criteria: New edge case test file runs and passes with `npx playwright test tests/e2e/edge-cases.spec.mjs`
      QA scenarios: Happy: edge case tests pass. Failure: test timeout or assertion failure. Evidence: .omo/evidence/task-6-1-project-control-system.txt
      Commit: Y | test: ✅ 添加 E2E 边缘用例测试

- [ ] 6.2 Add npm scripts for all E2E tests
      What to do / Must NOT do: In `package.json`, add scripts: `"e2e:module-verify": "npx playwright test tests/e2e/module-verify.spec.mjs"`, `"e2e:func-happy": "npx playwright test tests/e2e/func-verification-happy.spec.mjs"`, `"e2e:func-error": "npx playwright test tests/e2e/func-verification-error.spec.mjs"`, `"e2e:drift": "node tests/e2e/drift-binding.mjs"`, `"e2e:edge": "npx playwright test tests/e2e/edge-cases.spec.mjs"`, `"e2e:all": "npm run e2e:core && npm run e2e:module-verify && npm run e2e:func-happy && npm run e2e:func-error && npm run e2e:drift && npm run e2e:edge"`. Do NOT change existing scripts.
      Parallelization: Wave 8 | Blocked by: Phase 5 gate | Blocks: — | Can parallelize with: 6.1
      References: `package.json` (existing scripts section), `tests/e2e/` (all test files)
      Acceptance criteria: `npm run e2e:all` executes all E2E tests (though individual tests may fail if backend not running — document this)
      QA scenarios: Happy: all script names are valid and runnable. Evidence: .omo/evidence/task-6-2-project-control-system.txt
      Commit: Y | chore: 🔧 添加全部 E2E 测试 npm 脚本

- [ ] 6.3 Performance audit: build times and bundle size
      What to do / Must NOT do: Measure and record: `npx vite build --emptyOutDir=false` time, `go build ./backend/...` time, `dist/` directory size (gzipped). Document baseline in `PROJECT_STATUS.md`. If build time exceeds 60s or bundle exceeds 2MB gzipped, note as a risk — but do NOT optimize in this task.
      Parallelization: Wave 8 | Blocked by: Phase 5 gate | Blocks: — | Can parallelize with: 6.4
      References: `dist/` (build output), `package.json` (build script), `PROJECT_STATUS.md`
      Acceptance criteria: Build times and bundle size documented in PROJECT_STATUS.md
      QA scenarios: Happy: measurements recorded. Evidence: .omo/evidence/task-6-3-project-control-system.txt
      Commit: Y | docs: 📝 记录构建性能基线

- [ ] 6.4 Error message consistency review
      What to do / Must NOT do: Audit all Go handler error messages (grep for `httpx.Error`) and React toast error messages (grep for `toast.error`). Check for: (1) mixed Chinese/English, (2) inconsistent format, (3) misleading messages. Fix any found issues. Do NOT change successful response formats.
      Parallelization: Wave 8 | Blocked by: Phase 5 gate | Blocks: — | Can parallelize with: 6.3
      References: `backend/internal/platform/server/*.go` (all handler files), `src/pages/**/*.tsx` (all page files)
      Acceptance criteria: All error messages are in Chinese, follow consistent format, and are user-actionable
      QA scenarios: Happy: grep for English-only error messages returns zero in server handlers. Evidence: .omo/evidence/task-6-4-project-control-system.txt
      Commit: Y | style: 💄 统一错误消息格式

- [ ] 6.5 Update PROJECT_STATUS.md (final comprehensive version)
      What to do / Must NOT do: Rewrite `PROJECT_STATUS.md` to reflect the post-plan state. Include: (1) updated module coverage table (all 10 domains now have backend modules), (2) resolved issues (2 Go test fixes, CI fixes, as any cleanup, thin pages), (3) new baselines (test counts, build times), (4) remaining known gaps (if any), (5) architecture decisions made during this plan. Follow existing PROJECT_STATUS.md format and Chinese language convention.
      Parallelization: Wave 8 | Blocked by: 6.1-6.4 | Blocks: 6.7
      References: `PROJECT_STATUS.md` (existing format), `.omo/drafts/project-control-system.md` (decisions log)
      Acceptance criteria: PROJECT_STATUS.md reflects post-plan reality; all resolved issues marked as such; new baselines recorded
      QA scenarios: Happy: reading PROJECT_STATUS.md gives accurate picture of current state. Evidence: .omo/evidence/task-6-5-project-control-system.txt
      Commit: Y | docs: 📝 更新 PROJECT_STATUS.md 最终版

- [ ] 6.6 Update AGENTS.md if project patterns changed
      What to do / Must NOT do: Review `AGENTS.md` for stale information after all changes. Check: (1) directory structure still accurate (new modules added), (2) architecture decisions section needs updates, (3) known gotchas updated (removed resolved issues, added new ones). If nothing changed, note it and skip. Do NOT rewrite AGENTS.md unnecessarily.
      Parallelization: Wave 8 | Blocked by: Phase 5 gate | Blocks: — | Can parallelize with: 6.5
      References: `AGENTS.md` (project rules file), `backend/internal/modules/` (new module directories)
      Acceptance criteria: AGENTS.md accurately reflects current project structure and gotchas
      QA scenarios: Happy: AGENTS.md directory table includes new modules; no stale gotchas. Evidence: .omo/evidence/task-6-6-project-control-system.txt
      Commit: Y | docs: 📝 更新 AGENTS.md 项目规则

- [ ] 6.7 Phase 6 Final gate: Production readiness sign-off
      What to do / Must NOT do: Run the complete verification suite: (1) `go test ./backend/... -v` (all Go tests pass), (2) `npx vitest run` (all frontend tests pass), (3) `npm run e2e:all` (all E2E tests pass), (4) `go build ./backend/...` (backend builds), (5) `npx vite build --emptyOutDir=false` (frontend builds), (6) `grep -r "as any" src/` (zero matches), (7) `grep -r "TODO\|FIXME\|HACK" backend/internal/` (review and document any remaining). All seven checks must pass. Generate a summary report at `.omo/evidence/task-6-7-project-control-system.md`.
      Parallelization: Wave 8 | Blocked by: 6.5 | Blocks: —
      Acceptance criteria: All 7 checks pass; summary report generated
      QA scenarios: Happy: all checks exit 0. Failure: any non-zero exit — fix before declaring complete. Evidence: .omo/evidence/task-6-7-project-control-system.md
      Commit: N (final gate check, may commit summary report)

## Final verification wave

> Runs in parallel after ALL todos. ALL must APPROVE. Surface results and wait for the user's explicit okay before declaring complete.

- [ ] F1. Plan compliance audit: Verify every todo has references + acceptance criteria + QA scenarios. Check for: missing commits, skipped gates, unverified extraction.
- [ ] F2. Code quality review: Run `go vet ./backend/...`, `npx tsc --noEmit`, check for new `as any` or `@ts-ignore` additions.
- [ ] F3. Real manual QA: Run the full E2E suite against a running backend + frontend. Verify all 10 business domains load correctly.
- [ ] F4. Scope fidelity: Verify no new features were added, no framework migrations occurred, no database schema redesigns happened beyond fixing the migration gap.

## Commit strategy

- One commit per completed todo (where Commit: Y)
- Follow convention: `<type>: <emoji> <subject>` with Chinese subjects for feat/fix
- Types used: fix (Phase 1, 4), refactor (Phase 2), feat (Phase 3, 4), test (Phase 5), ci (Phase 5), docs (Phase 6), style (Phase 6), chore (Phase 5, 6)
- No commit for gate check todos (Commit: N)
- Push after each completed wave, not per-todo

## Success criteria

1. All 50 tasks completed with evidence artifacts in `.omo/evidence/`
2. `go test ./backend/...` passes with zero failures (≥20 test functions total)
3. `npx vitest run` passes (≥10 test cases total)
4. `npm run e2e:all` passes with zero failures
5. `grep -r "as any" src/` returns zero matches
6. `grep -r "TODO\|FIXME" backend/internal/` returns only documented/acceptable items
7. `server.go` is under 500 lines (excluding route registration)
8. All 10 business domains have dedicated `modules/*/` packages with service structs
9. CI pipeline has 4 hard-gate jobs (build+test, lint, backend-test, e2e)
10. PROJECT_STATUS.md reflects accurate post-plan state
11. AGENTS.md accurately reflects current project patterns
