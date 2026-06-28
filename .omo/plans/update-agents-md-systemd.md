# update-agents-md-systemd - Work Plan

## TL;DR (For humans)

<!-- Fill this LAST, after the detailed plan below is written, so it summarizes the REAL plan. -->
<!-- Plain English for a non-engineer: NO file paths, NO todo numbers, NO wave/agent/tool names. -->

**What you'll get:** AGENTS.md 的 Commands 部分从手写 `npm run dev` 替换为完整的 systemd 服务管理命令（启停/状态/日志），同时更新 Known Gotchas 中过时的 MSW HTTPS 说明。

**Why this approach:** 项目前后端已通过 systemd 管理（`datagov-api.service` + `datagov-frontend.service`），文档应与实际运维方式一致，避免误导。

**What it will NOT do:** 不改动架构描述、后端 Go 约定、UI 风格等非相关章节；保留构建验证命令。

**Effort:** Quick
**Risk:** Low - 纯文档修改，不涉及代码逻辑
**Decisions to sanity-check:** 无

Your next move: approve this plan, then `$start-work`.

---

> TL;DR (machine): <1 line - effort, risk, deliverables>

## Scope

### Must have

### Must NOT have (guardrails, anti-slop, scope boundaries)

## Verification strategy

> Zero human intervention - all verification is agent-executed.

- Test decision: <TDD | tests-after | none> + framework
- Evidence: .omo/evidence/task-<N>-update-agents-md-systemd.<ext>

## Execution strategy

### Parallel execution waves

> Target 5-8 todos per wave. Fewer than 3 (except the final) means you under-split.

### Dependency matrix

| Todo | Depends on | Blocks | Can parallelize with |
| ---- | ---------- | ------ | -------------------- |

## Todos

> Implementation + Test = ONE todo. Never separate.

<!-- APPEND TASK BATCHES BELOW THIS LINE WITH edit/apply_patch - never rewrite the headers above. -->

- [ ] 1. Replace AGENTS.md Commands with systemd-based service management
     What to do: Replace lines 16-33 (Commands + dev URL) with systemd service management section. Include: systemctl start/stop/restart/status for datagov-api and datagov-frontend, journalctl log viewing, enable commands, unit file locations, deployment notes (prebuilt binary path /opt/datagov/bin/datagov-api, working dir /data/DataGov, vite dev server on :5174 HTTPS), Go rebuild command, build validation command, access URL. Update Known Gotchas line 379 (MSW HTTPS → systemd-related). Keep `npx vite build --emptyOutDir=false` as build validation.
     Must NOT do: Do not modify Frontend/Backend architecture sections. Do not add systemd unit file content verbatim. Do not remove existing build validation. Do not touch sections outside Commands + Known Gotchas.
     Parallelization: Wave 1 | Blocked by: none | Blocks: none
     References: AGENTS.md lines 16-33 (current Commands section), lines 376-383 (Known Gotchas, especially line 379 MSW HTTPS); systemd units at /etc/systemd/system/datagov-api.service, /etc/systemd/system/datagov-frontend.service; systemctl list-units shows 2 services
     Acceptance criteria:
  1. `grep -c 'systemctl' AGENTS.md` > 0
  1. `grep 'datagov-api' AGENTS.md | wc -l` >= 3
  1. `grep 'journalctl' AGENTS.md | wc -l` >= 2
  1. `grep 'npx vite build' AGENTS.md | wc -l` >= 1 (build validation preserved)
  1. `grep 'MSW service worker' AGENTS.md` returns nothing (gotcha removed)
     QA scenarios:
  - Happy: Read the updated section — verify all 4 acceptance criteria pass
  - Failure: Verify old `npm run dev` in Commands is gone — `grep 'npm run dev' AGENTS.md` should return 0 (only in systemd ExecStart reference)
    Evidence: .omo/evidence/task-1-update-agents-md-systemd.txt
    Commit: Y | docs: 📝 更新 AGENTS.md 为 systemd 服务管理文档

## Final verification wave

> Runs in parallel after ALL todos. ALL must APPROVE. Surface results and wait for the user's explicit okay before declaring complete.

- [ ] F1. Plan compliance audit
- [ ] F2. Code quality review
- [ ] F3. Real manual QA
- [ ] F4. Scope fidelity

## Commit strategy

## Success criteria
