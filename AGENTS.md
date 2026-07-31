# AGENTS.md

This file provides guidance to Qoder (qoder.com) when working with code in this repository.

## Project Context

DataGov is a React + Vite + Tailwind single page application for a commercial-style data governance and data development platform.

Primary stack:

- React 19
- Vite 7
- Tailwind CSS 4
- MSW mock APIs
- Monaco editor via `@monaco-editor/react`
- Lucide icons

The product should feel like an enterprise data governance workbench: dense, structured, dark themed, and operational. Avoid marketing-page layouts, decorative hero sections, and generic empty cards.

## Commands

The project runs via systemd services on the server:

```bash
# Frontend (npm run dev)
sudo systemctl start datagov-frontend
sudo systemctl stop datagov-frontend
sudo systemctl restart datagov-frontend
sudo systemctl status datagov-frontend

# Backend API (prebuilt binary at /opt/datagov/bin/datagov-api)
sudo systemctl start datagov-api
sudo systemctl stop datagov-api
sudo systemctl restart datagov-api
sudo systemctl status datagov-api

# View real-time logs
sudo journalctl -fu datagov-frontend
sudo journalctl -fu datagov-api
```

### Local development (run directly, not via systemd)

```bash
npm run dev                              # Vite dev server (default http://127.0.0.1:5174/)
go run ./backend/cmd/datagov-api         # Backend API (needs DATAGOV_DATABASE_URL)
```

### Build & test

```bash
npm run build                            # vite build (frontend quality gate)
npm run test                             # vitest run — all frontend unit tests
npx vitest run src/test/api.test.ts      # run a single frontend test file
cd backend && go test ./...              # all Go tests (integration tests self-skip without DATAGOV_DATABASE_URL)
cd backend && go test ./internal/modules/quality/...   # single Go package
```

### E2E (Playwright + shell smoke; require running FE/BE)

```bash
npm run e2e:core          # single smoke path (node)
npm run e2e:fe-no-be      # FE renders from real backend, no mock (--workers=1)
npm run e2e:module-verify # per-module route verification
npm run e2e:all           # full playwright config
bash scripts/smoke-fe-no-be.sh          # ~48 read routes; override target: API_BASE=http://127.0.0.1:8091/api/v1
bash scripts/smoke-collect-stub.sh      # offline collect chain via backend/cmd/collectstub (no real Drift)
```

The production backend runs on `:8091`; the frontend dev server on `:5174`.

## Editing Rules

- Do not revert user changes or unrelated dirty worktree files.
- Keep changes scoped to the requested page or module.
- Use existing project patterns before introducing new abstractions.
- Use `apply_patch` for manual edits.
- Do not use destructive git commands.
- Keep UI text in normal Chinese. Do not introduce mojibake or garbled Chinese.
- If editing files that already contain garbled Chinese, fix only the affected nearby strings unless the task asks for broader cleanup.

## UI Direction

Follow the existing enterprise dark UI:

- Use compact, work-focused layouts.
- Prefer full workbench surfaces over floating card-heavy composition.
- Use restrained borders, slate backgrounds, cyan accents, and clear density.
- Keep page sections aligned with existing data governance pages.
- Avoid nested cards unless they represent repeated items, modals, or framed tools.
- Do not add decorative gradient blobs or marketing-style hero areas.
- Ensure text does not overflow buttons, tabs, cards, or sidebars.

For data development pages, use `src/pages/development/DataModeling.tsx` as a layout reference where applicable:

- One integrated work area container.
- Left and right panes visually connected.
- Left pane and right pane may use different background colors.
- Avoid unnecessary gaps between navigation/tree panes and main work areas.

## Menu Architecture

The app should expose a complete commercial data governance skeleton, even when some capabilities are not fully implemented.

Current agreed structure:

- Keep a complete governance platform menu.
- Remove `task-develop` as a separate menu item because it overlaps with script development, data sync, real-time compute, and orchestration.
- Remove `resource-manage` from the data development menu unless a clear execution-resource module is introduced later.
- Do not let unimplemented menu items silently fall back to the dashboard. Use a clear capability placeholder if wiring skeleton pages.

Core modules expected in the platform:

- Dashboard
- Data assets
- Metadata management
- Data standards
- Data development
- Data quality
- Data security
- Data services
- Approval center
- System management

## Script Development Page

Main file:

```text
src/pages/development/ScriptDev.tsx
```

Important behavior:

- Script type must be capability-based, not only `sql/python/shell`.
- SQL dialects should be distinguished at the business-model level: MySQL SQL, PostgreSQL SQL, Hive SQL, ClickHouse SQL.
- Monaco language may still be generic `sql` for SQL dialects, but `scriptType`, `editorLanguage`, and `dialect` should remain explicit.
- Data source filtering must come from the selected script template/capability.
- Shell task normally does not require a data source.
- New scripts should be created inside the current folder or requested parent folder, not as a disconnected separate tree.
- Left tree and editor should look like one integrated IDE surface.
- Tab overflow should keep the active/new tab visible.
- Tree actions should use right-click context menus where agreed.

## Validation

After frontend changes:

1. Run `npm run build` (on Windows use `npx.cmd vite build --emptyOutDir=false` — see Known Gotchas).
2. Run `npm run test` when logic/services/components change.
3. When the change affects UI behavior, verify in browser at `http://127.0.0.1:5174/`.
4. Check for console errors and horizontal overflow on changed pages when layout is touched.

## Progress Tracking

Project progress is tracked in:

```text
PROJECT_STATUS.md
```

Update this file when a feature area is completed, a product or architecture decision is made, a menu item changes, or a known issue is discovered or resolved. Keep updates concise and high-signal.

## Mock Data

Mock data lives mainly in:

```text
src/mock/data.ts
src/mock/handlers.ts
```

MSW handlers are used for local API behavior. Keep mock shape compatible with existing UI unless the task explicitly changes API contracts.

Pages must not hardcode business mock rows, templates, or option datasets inside React components. Put simulated business data in `src/mock/data.ts`, expose it through MSW handlers in `src/mock/handlers.ts`, and access it from pages through functions in `src/services/api.ts`.

Acceptable component-local constants are limited to UI-only configuration such as colors, labels, tab definitions, status display metadata, and empty form defaults. If the data represents platform objects such as quality rules, standards, assets, scripts, users, roles, tasks, or templates, route it through the mock API layer.

When adding a new feature page backed by mock data:

1. Add mock records or templates in `src/mock/data.ts`.
2. Add MSW endpoints in `src/mock/handlers.ts`.
3. Add service functions in `src/services/api.ts`.
4. Load data in the page through the service functions.
5. Keep create/update/status interactions going through the same mock API path, even if MSW only mutates in-memory arrays.

## Code Organization

```
src/
├── App.tsx                  # Root component — auth, routing, layout shell
├── main.tsx                 # Entry point, MSW init
├── index.css                # Tailwind import + global keyframes
├── components/
│   ├── ai/                  # AI assistant panel + chat UI
│   ├── common/              # Shared UI: Skeleton, InlineEdit, badges, modals
│   └── layout/              # Sidebar, Header
├── constants/               # UI-only config: colors, labels, tab defs, form defaults
├── hooks/                   # Custom hooks: useDebounce, useTableSort, etc.
├── mock/
│   ├── data.ts              # All mock business records and templates
│   └── handlers.ts          # MSW request handlers
├── navigation/
│   └── registry.tsx         # Menu tree + route view map + MenuItem types
├── pages/
│   ├── approvals/           # ApprovalCenter.tsx
│   ├── asset/               # 7 files: AssetOverview, AssetRegister, DataCatalog, DataLineage, DataMap, BusinessDomainManage, components/
│   ├── auth/                # Login, Register, ForgotPassword forms
│   ├── dashboard/           # Dashboard.tsx, DataGovernancePanel.tsx
│   ├── development/         # DataModeling, DataSync, RealtimeCompute, ScriptDev, TaskOps, TaskOrchestration, TaskSchedule
│   ├── home/                # GovernanceHome.tsx
│   ├── metadata/            # DataSource, MetadataCollect, MetadataManage, MetadataModel
│   ├── quality/             # QualityCheck, QualityMonitor, QualityReport, QualityRules, MetricManage
│   ├── security/            # AccessControl, AuditLog, DataMask, SecurityLevel, SensitiveScan
│   ├── service/             # DataServiceApi, DataSharing
│   ├── standard/            # StandardDef, StandardMap, StandardEval, CodeManage
│   └── system/              # UserManage, RoleManage, OrgManage, NotificationManage, OperationLog, SystemConfig, DriftIntegration, TagDictionary
├── services/
│   └── api.ts               # All API calls, auth helpers (getStoredAuthToken, persistAuthSession, clearAuthSession)
├── types/
│   └── api.ts               # Centralized API request/response types
└── utils/
    └── permissions.ts       # hasPermission, role-based access helpers
```

### File Naming

- **Pages**: PascalCase files (e.g., `ScriptDev.tsx`, `DataLineage.tsx`) inside kebab-case domain directories (e.g., `pages/standard/`)
- **Components**: PascalCase files (e.g., `InlineEdit.tsx`)
- **Hooks**: camelCase with `use` prefix: `useDebounce.ts`
- **Services**: flat `api.ts` — all exports are named (no default export)
- **Types**: flat `api.ts` — interfaces/types centralized, not co-located with components

## TypeScript Conventions

From `tsconfig.json`:

```json
{
  "strict": true,
  "noUnusedLocals": true,
  "noUnusedParameters": true,
  "noFallthroughCasesInSwitch": true
}
```

**Hard constraints**:

- Never use `as any`, `@ts-ignore`, or `@ts-expect-error`
- Never leave unused imports, variables, or parameters — the compiler will reject them
- Never use `// eslint-disable` (no ESLint configured; compiler is the linter)

**Type patterns** (observed across the codebase):

- Local interfaces/types defined at the top of each page file — **do not** put page-specific types into `src/types/api.ts` unless they cross API boundaries
- Union types for status fields: `type StandardStatus = "draft" | "reviewing" | "published" | "offline"`
- Status config maps follow this exact shape:
  ```ts
  const STATUS_CONFIG = {
    draft: {
      label: "草稿中",
      color: "text-slate-400",
      bg: "bg-slate-500/15",
      border: "border-slate-500/30",
      dot: "bg-slate-400",
    },
    // ...
  };
  ```
- Imports: absolute `@/` for cross-directory, relative `../../` for same-directory neighbors
- Named imports only — no `import * as` or default re-exports of modules
- Default export for page components, named exports for services and utilities

## React Component Patterns

- **State**: local `useState` and `useEffect` — no global state library (no zustand/redux/context providers)
- **Props drilling**: passed through props, not context
- **Lifecycle**: event listeners cleaned up in `useEffect` return; `let canceled = false` pattern for async cleanup
- **Auth**: auth state read from `localStorage` via helper functions in `api.ts`, no dedicated auth context
- **Error handling**: `fetchJson()` throws on non-0 code. Pages use `try/catch` with `react-hot-toast` for user-facing errors
- **Empty/loading states**: pages must handle loading (`CardSkeleton`), empty (`EmptyState`), and error states — do not render blank when data is missing

## API Patterns

All API calls go through `src/services/api.ts`. **Never call `fetch()` directly from a component.**

```ts
// Response convention (both mock and real backend)
// Success: { code: 0, message: "success", data: ... }
// Error:   { code: errCode, message: "error description" }

// fetchJson() auto-checks code !== 0 and throws
async function fetchJson(url: string, options?: RequestInit): Promise<any>;
```

**CRUD naming** (follow existing pattern exactly):

```ts
fetchXxx(); // GET    /resource
createXxx(data); // POST   /resource
updateXxx(id, data); // PUT    /resource/{id}
offlineXxx(id); // POST   /resource/{id}/offline
```

**Request/response types** go in `src/types/api.ts`. Use the existing naming convention: `CreateXxxData`, `UpdateXxxData`, `XxxData` for responses.

## Backend (Go)

> 📁 详见 `backend/AGENTS.md` — Go 专属的模块提取模式、迁移规范、handler 架构。

The Go backend at `backend/` is a **stdlib HTTP server** with modular service architecture.

### Architecture

```
backend/
├── cmd/datagov-api/main.go    # Entry — wires config, DB, Redis, starts server
├── internal/
│   ├── modules/               # Feature modules — each gets a Service struct
│   │   ├── ai/
│   │   ├── approvals/
│   │   ├── assets/
│   │   ├── development/
│   │   ├── iam/
│   │   ├── metadata/
│   │   ├── quality/
│   │   ├── security/
│   │   ├── service/
│   │   ├── standard/
│   │   ├── system/
│   │   └── tagdict/
│   └── platform/              # Shared infrastructure
│       ├── config/            # Env-based config (DATAGOV_* prefix)
│       ├── database/          # pgx/v5 pool
│       ├── drift/             # Drift API client
│       ├── httpx/             # JSON response helpers
│       ├── idutil/            # UUID generation
│       ├── redisx/            # go-redis client
│       ├── server/            # HTTP mux, route registration, middleware
│       └── vault/             # Vault API client
└── migrations/                # SQL migration files (auto-run on startup)
```

### Go Conventions

- **Router**: Go 1.22+ pattern routing (`"GET /api/v1/health"`, `"POST /api/v1/assets/register"`)
- **Service pattern**: Each module is a `*Service` struct created in `server.New()`, with DB injected
- **Handlers**: Methods on `*Server`: `server.handleListDataSources`, `server.handleCreateDataSource`
- **Middleware**: `cors()`, `requestLog()`, `recover()` — chained as `server.recover(server.cors(server.requestLog(server.mux)))`
- **Error responses**: `httpx.Error(w, http.StatusXXX, errCode, "message")`
- **Dependencies**: pgx/v5 (PostgreSQL), go-redis/v9, golang.org/x/crypto (bcrypt)
- **Config**: Environment variables with `DATAGOV_` prefix, loaded from `.env.local` (gitignored). Template in `backend/.env.example`
- **No framework**: Pure stdlib — no gin, chi, echo, or fiber
- **Migrations**: `backend/migrations/*.sql` — auto-run on startup unless `DATAGOV_AUTO_MIGRATE=false`

### When editing backend code

- Keep routes in `server.go` `routes()` method — follow the existing `METHOD /path` pattern
- Module logic goes in `internal/modules/{module}/`, not in server.go
- New database tables need a migration in `backend/migrations/`
- Config keys go through `internal/platform/config/`, not hardcoded or read directly from env

## Styling

- **Tailwind CSS 4** with `@import "tailwindcss"` in `index.css` (no `tailwind.config.js`)
- Custom keyframes and global animations in `index.css` (`.animate-shake`, `float1`–`float3`, `fadeIn`)
- **Color palette** (dark theme):
  - Background: `bg-slate-950` (main), `bg-slate-900` (cards), `bg-slate-800` (form inputs)
  - Accent: `bg-cyan-500/10` (selected rows), `text-cyan-400` (links, active)
  - Borders: `border-slate-700/50` or `border-slate-700`
  - Text: `text-slate-300` (body), `text-slate-400` (secondary), `text-white` (headings)
  - Status colors: `text-emerald-400` (success), `text-amber-400` (warning), `text-red-400` (error)
- Use `clsx` + `tailwind-merge` for conditional classes when available
- Do not create CSS modules or separate stylesheets — keep styles in Tailwind classes
- Do not introduce a CSS preprocessor (SASS/LESS)

## Runtime Dependencies & Graceful Degradation

The backend's **only hard startup dependency is PostgreSQL** (`DATAGOV_DATABASE_URL`). All other integrations degrade gracefully, which is why ~80% of the platform is developable/testable with Postgres alone:

- **Vault** (`DATAGOV_VAULT_ENABLED`, default off): when disabled or unreachable, Bootstrap falls back to plaintext credentials instead of blocking startup. Existing data sources whose credentials are stored as vault `secret_ref` will error on credential reads when Vault is off — use plaintext-credential data sources for DB-only work.
- **Redis** (`redisx`): lazily connected; AI rate limiting silently skips when Redis is absent.
- **Drift** (federation HTTP client): a nil/unavailable Drift client returns friendly Chinese errors, not 500s. Data-source CRUD, metadata/collect config, ~50 development endpoints are pure Postgres. Only `test`/`sync`/`preview`, `drift-instances/provision` + binding registration, and `scripts/{id}/run` / `collect-tasks/{id}/run` truly need Drift.
- **MiniMax key**: AI conversation/preference endpoints work without it; only send-message endpoints return `503 "AI 模型服务未配置"` (`ErrProviderNotConfigured`).

Key local-only switches (never enable in production): `DATAGOV_DRIFT_PROXY_MODE=true` lets PostgreSQL data sources connect directly to `information_schema` for full test/sync validation without Drift; `DATAGOV_DRIFT_ONLY_CONNECTION_TEST=false` enables a direct connection-test fallback. `DATAGOV_SAMPLE_DATABASE_URL` controls whether the `ds-sample-postgresql` sample data source is seeded — its absence is normal for a clean DB.

**DB-only instance recipe** (config auto-loads `.env.local` from CWD and `backend/.env.local`, so run from a neutral dir with `env -i` to isolate):

```bash
cd /tmp && env -i PATH=/usr/local/go/bin:/usr/bin:/bin HOME=/root \
  DATAGOV_DATABASE_URL='postgres://user:pass@127.0.0.1:5432/datagov_verify?sslmode=disable' \
  DATAGOV_API_PORT=8095 DATAGOV_MIGRATIONS_DIR=/root/qoder/DataGov/backend/migrations \
  /opt/datagov/bin/datagov-api
```

## Testing

- **Frontend unit** (Vitest + jsdom): tests live in `src/test/` (component tests under `src/test/components/`, API tests in `src/test/api.test.ts`). Run `npm run test`; single file via `npx vitest run <path>`.
- **Backend** (Go): unit tests use **pgxmock** against an interface-typed `Service.db` (see the `poolIface`/`Pool` pattern); the `drift` package uses `httptest`. Integration tests **self-skip** when `DATAGOV_DATABASE_URL` is unset — set it explicitly in CI to avoid a false all-green.
- **E2E** (Playwright, `tests/e2e/*.spec.mjs`): `fe-no-be` asserts pages render from the real backend; `module-verify`, `func-verification-happy/error`, `drift`, `edge-cases`, `collect-flow` cover flows. Node smoke: `core-path.mjs`.
- **Shell smoke**: `scripts/smoke-fe-no-be.sh` (read-route curl matrix, `API_BASE` overridable), `scripts/smoke-collect-stub.sh` (offline collect chain via `backend/cmd/collectstub`).
- After any edit, ensure no new compiler/LSP diagnostics on changed files.

## Git Commit Conventions

From existing commit history:

```
feat: ✨ 接入生产级 AI Copilot 后端闭环
feat(drift): complete 4 federation plan deliverables
fix: 🐛 修复脚本开发页
docs: 📝 添加脚本开发界面增强实现计划文档
chore: 🔧 清理根目录临时脚本
chore: commit pre-existing worktree changes
```

**Rules**:

- Format: `<type>(<scope>): <emoji> <subject>` or `<type>: <emoji> <subject>`
- Types: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `chore`, `revert`
- Emoji mapping: feat:✨ | fix:🐛 | docs:📝 | style:💄 | refactor:♻️ | perf:⚡ | test:✅ | chore:🔧 | revert:⏪
- Subject in **Chinese** for feature/fix, English acceptable for chore/docs
- Optional scope: `feat(drift):` or `feat:`
- Never commit secrets, `.env.local`, or large binary files

## Architecture Decisions

| Decision                                   | Rationale                                                                                                         |
| ------------------------------------------ | ----------------------------------------------------------------------------------------------------------------- |
| No global state library                    | App complexity doesn't yet warrant it; prop drilling suffices                                                     |
| Stdlib Go backend (no framework)           | Minimize dependencies; Go 1.22 routing is sufficient                                                              |
| MSW for mock API                           | Browser service workers intercept real `fetch()` calls — zero code changes between mock and real backend          |
| Single `api.ts` service file               | All calls in one place avoids import spaghetti; split only when it exceeds maintainability                        |
| Page-local type definitions                | Types that don't cross API boundaries live with their page — avoids premature abstraction                         |
| Monolithic service resolver in `server.go` | All modules wired at startup; each module is a `*Service` struct with DB injected                                 |
| `VITE_BACKEND_TARGET` proxy pattern        | Vite proxies specific `/api/v1/*` paths to Go backend when `VITE_BACKEND_TARGET` is set; MSW intercepts otherwise |

## Known Gotchas

- `npm run build` may fail on Windows when `dist/index.html` is locked — use `npx.cmd vite build --emptyOutDir=false`
- Frontend runs under systemd as `datagov-frontend.service`; view logs via `sudo journalctl -fu datagov-frontend`
- AI Copilot backend uses `MiniMax-M3` model — do not hardcode model names in frontend; backend returns capabilities list
- Drift integration is federated: `DATAGOV_DRIFT_*` env vars configure the Drift API client
- Self-signed certs in `.cert/` are gitignored — each dev generates their own
- `sidebarCollapsed` state in `App.tsx` uses `lg:ml-16` vs `lg:ml-64` — any sidebar width change must update both values

## Project Control System Learnings

### 1. Quick agents over unspecified-high for module extraction

When splitting handler extractions, `quick` category agents completed in 1-3 minutes each, while `unspecified-high` (Sisyphus-Junior via Go proxy) got stuck for 5+ minutes with no output. Use 3 parallel quick agents (proxy file + handler file + removal) for extraction tasks.

### 2. Parallel extraction pattern

For extracting inline handlers from `server.go` into modules, the proven pattern is 2 parallel quick agents (create proxy handlers in `platform/server/X.go`, create actual implementations in `modules/X/handlers.go`) followed by 1 quick agent (remove code from `server.go` + wire imports/fields/init).

### 3. Type mismatch handling

When service.go row types don't match server.go row types (e.g., security module), define types directly in `handlers.go` at package level rather than adapting handler logic. Pure extraction means ZERO logic changes.

### 4. Migration gap check

Migration 000015 was missing (jumped from 000014 to 000016). Created placeholder to fill gap. Check for migration sequence gaps before adding new migrations.

### 5. Test pattern for concrete pgxpool.Pool

Define an interface (poolIface or Pool) matching `Exec`/`Query`/`QueryRow`, change `Service.db` from concrete `*pgxpool.Pool` to interface, then use pgxmock for table-driven tests.

### 6. E2E edge case template

- Auth guard: no login → only login form visible
- Empty state: page renders with no data
- Navigation: sidebar click through 3 pages, verify URL + heading

### 7. Error audit pattern

Scan all `httpx.Error` calls across 18 handler files. Categories: Chinese ✅, English (inconsistent), Mixed (Chinese+English), Dynamic (variable). Found 357 calls, 13% English.

### 8. Go handler naming convention

Handlers in `modules/X/handlers.go` use PascalCase `HandleXxx` (exported), proxy handlers in `platform/server/X.go` use camelCase `handleXxx` (unexported, matching original server.go names).
