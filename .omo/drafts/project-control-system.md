---
slug: project-control-system
status: awaiting-approval
intent: clear
pending-action: write .omo/plans/project-control-system.md
approach: 6-phase milestone roadmap with quality gates, sprint-level task backlog, and automated control checkpoints.
---

# Draft: project-control-system

## Components (topology ledger)

| id             | outcome                                                                                                        | status | evidence path                                                                               |
| -------------- | -------------------------------------------------------------------------------------------------------------- | ------ | ------------------------------------------------------------------------------------------- |
| roadmap        | 6-phase Milestone Roadmap (Phase 1-6) with dependency matrix and entry/exit gates                              | active | Derived from module coverage matrix; server.go:161KB inline handlers; explore audits        |
| control-system | Quality Gate Framework with automated CI checks, code review criteria, and acceptance checklists per phase     | active | Based on existing CI (.github/workflows/ci.yml:118) + explore audits                        |
| todo-backlog   | ~50-70 sprint-level tasks with dependencies, references, acceptance criteria, and agent-executable QA per task | active | Sized from module gap analysis: 4 missing modules, 2 test failures, 13 as any, 3 thin pages |

## Open assumptions (announced defaults)

| assumption                | adopted default                                                               | rationale                                                                                                                         | reversible?                                |
| ------------------------- | ----------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------ |
| Module extraction pattern | Extract quality/security/standard into dedicated `internal/modules/` packages | Follows existing 8-module pattern (ai, approvals, assets, development, iam, metadata, system, tagdict); breaks up 161KB server.go | Yes - can keep inline if decides otherwise |
| Service module scope      | Phase 2 stub (inline handlers + migrations), Phase 4 full implementation      | Service has zero backend and zero migrations; stubbing first gives frontend real API, full impl later                             | Yes                                        |
| Phase ordering            | Dependency-driven: fix broken → fill gaps → polish                            | Repo evidence: 2 Go test failures block CI; server.go split enables parallel work; thin pages depend on backend completion        | Yes                                        |
| Task granularity          | Sprint-level items (2-5 days each), ~50-70 total                              | Sized for 3-6 month timeline with 6 phases; matches existing task breakdown patterns in PROJECT_STATUS.md                         | Yes                                        |
| Control rigor             | Standard: CI gates + code review + test pass + E2E pass per phase             | Existing CI has 4 jobs (1 broken, 1 empty, 1 manual-only); matches enterprise data governance product posture                     | Yes                                        |
| Test strategy             | tests-after for existing code, TDD for new modules                            | Existing modules lack test infrastructure; new modules (quality, security, standard) will have TDD by default                     | Yes - can shift to full TDD                |

## Findings (cited - path:lines)

### Frontend (51 TSX pages, 46 production-ready)

- **46/51 pages are REAL**: Full API integration via `fetchJson()` → MSW or Go backend passthrough; loading/error/empty states; CRUD + pagination + sorting
- **3 THIN pages**: `src/pages/auth/RegisterForm.tsx` (no API call, client-side sim), `src/pages/auth/ForgotPasswordForm.tsx` (no API call, client-side sim), `src/pages/dashboard/DataGovernancePanel.tsx` (decorative only)
- **0 pages use CapabilityPlaceholder**: Only `App.tsx:174` uses it as `??` fallback for unmapped routes
- **13 `as any` occurrences**: `src/pages/metadata/MetadataModel.tsx`(8), `src/pages/standard/StandardDef.tsx`(1), `StandardMap.tsx`(1), `CodeManage.tsx`(1), `src/pages/development/DataModeling.tsx`(1), `src/components/common/InlineEdit.tsx`(1)
- **Vite proxy**: All 13 API paths proxy to Go backend; MSW handlers.ts 187 lines only task-ops mock

### Backend (42 Go files, 8+ modules)

- **8 production modules**: ai, approvals, assets, development, iam, metadata, system, tagdict — all have dedicated `modules/*/service.go` + handler files
- **3 inline modules**: quality, security, standard — all handlers in `server.go:system_phase2.go`, no dedicated `modules/*/` packages. Quality: CRUD REAL, analytics HARDCODED. Security: rules/assets CRUD REAL, distribution HARDCODED. Standard: ALL CRUD REAL (DB-backed)
- **1 missing module**: service — zero backend, zero handlers, zero migrations
- **server.go: 161KB** (3,470 lines) — contains ALL handler implementations inline
- **2 Go test failures**: `metadata/supported_types_test.go:119` (build error: unused `instances`), `drift/balancer/policy_test.go` (panic: index out of range [-1])
- **4 modules without Go package**: quality, security, standard, task-orchestration → all handlers inline in system_phase2.go

### Database (19 migrations)

- **Migration 000015 is MISSING**: Sequence jumps 000014 → 000016
- **000014** (task tables): No Go module package
- **000016** (quality tables): No Go module package — quality_rules, templates, check_batches, issues, alerts, reports, metrics
- **000017** (security tables): No Go module package — 9 tables (level_rules, assets, reviews, scan_tasks, data_rules, scan_results, mask_rules, access_policies, audit_logs)
- **000018** (standard tables): No Go module package — definitions, mappings, evaluations, codes, code_values
- **000019** (quality_rule columns alter): Partially covered by inline handlers

### Missing CRUD routes (have tables + Go types, no HTTP endpoints)

- `ai_prompt_templates` / `ai_quota_policies` — Go structs exist but no routes
- `asset_columns` — no direct `/api/v1/assets/tables/:id/columns` route
- `iam_user_risk_accounts` / `iam_role_risks` — read-only aggregate, no individual CRUD
- `iam_mfa_devices` — no MFA enrollment/crud routes
- `approval_requests` — routes may not be wired in server.go New() (unverified)

### Quality & Test (from explore audit)

- **CI**: `.github/workflows/ci.yml` 4 jobs; `frontend-lint` empty (only npm ci), `e2e-tests` manual-only, `backend-test` will FAIL on main (2 broken tests)
- **Go test**: 2 test files total, 2 failures, 93% packages pass (13/14)
- **E2E**: 6 scripts, 1060 lines; only `npm run e2e:core` formalized
- **Frontend unit tests**: ZERO (no Jest/Vitest in src/)
- **Build**: Frontend ✅ (8.46s), Backend ✅ (no errors)

## Decisions (with rationale)

| decision                            | rationale                                                                                                                       |
| ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| 6-phase milestone approach          | Chosen by user; fits 3-6 month timeline with clear checkpoints                                                                  |
| Phase 1: Fix broken (Go tests + CI) | Must fix first — 2 failing tests block CI, CI empty jobs waste resources                                                        |
| Phase 2: Split monolith + stub gaps | server.go (161KB) must be split before parallel work; missing service/quality/security/standard modules need dedicated packages |
| Phase 3: Backend completeness       | Fill missing CRUD routes, complete inline stubs to full implementations                                                         |
| Phase 4: Frontend hardening         | Fix as any, complete thin pages, add missing API calls                                                                          |
| Phase 5: Quality infrastructure     | Build test suite (frontend unit + Go integration), fix CI pipeline                                                              |
| Phase 6: Polish & ship              | E2E hardening, performance, documentation, PROJECT_STATUS.md update                                                             |

## Scope IN

- All 10 business domains' backend and frontend code
- 161KB server.go splitting into dedicated modules
- 19 database migrations (including fixing gap at 000015)
- All 51 TSX pages (hardening thin pages, removing as any)
- CI pipeline (4 jobs: build, test, lint, e2e)
- Go test suite (fix 2 failures, add coverage)
- Frontend test infrastructure (from zero)
- PROJECT_STATUS.md updates

## Scope OUT (Must NOT have)

- New feature development (no new business capabilities beyond completing existing)
- UI redesign or theme changes
- Framework migration (React 19 stays, Vite 7 stays, Tailwind 4 stays, Go stdlib stays)
- Database schema redesign (no new migrations beyond fixing gaps)
- Third-party integration changes (Drift federation stays, Vault stays)
- Infrastructure changes (systemd services stay, ports stay)
- TypeScript strictness changes (keep existing tsconfig.json)

## Open questions

| question                   | answer                                                                            | status           |
| -------------------------- | --------------------------------------------------------------------------------- | ---------------- |
| Timeline approach          | Phased milestones (3-6 months, 6 phases)                                          | ✅ decided       |
| Test strategy for new work | TDD for new modules (quality/security/standard/service); tests-after for existing | ⚠️ needs confirm |
| Service module depth       | Stub first (Phase 2), full implementation later (Phase 4)                         | ⚠️ needs confirm |

## Approval gate

status: plan-written
pending: await user sign-off on final plan
plan: .omo/plans/project-control-system.md (55 todos, 8 waves, 6 phases)
metis-review: 5 CRITICAL, 6 WARNING, 4 INFO → all addressed in plan v2 (C1–C5 fixed, W1–W8 fixed, I1–I5 documented)

## Post-Metis changes (v2)

- C1 RESOLVED: Clarified task-orchestration is inline server.go cleanup, not a separate module
- C2 RESOLVED: Concrete phase gates exist at 1.7, 2.10, 3.7, 4.8, 5.7, 6.7 with exact commands
- C3 RESOLVED: Vitest explicitly approved by user (open questions answered); AGENTS.md constraint noted
- C4 RESOLVED: Dependency matrix shows Phase 4 blocked by Phase 3 gate
- C5 RESOLVED: Added Prerequisites section referencing fix-5-codex-issues decisions
- W1–W2 FIXED: Migration count clarified (18→19 target); CI description corrected
- W3–W6 FIXED: `go vet`, `go build`, `npx vite build` added to verification gates; TS errors in Scope OUT
- W7 FIXED: supported_types_test.go task 1.1 now mentions both bugs (unused + shadowing)
- W8 FIXED: Removed iam_mfa_devices task 3.12 (table does not exist); READ-ONLY items noted
- I1–I5 DOCUMENTED: Ambiguous notation fixed; systemd note added; CRUD scope clarified; cadence specified
