---
slug: update-agents-md-systemd
status: awaiting-approval
intent: clear
pending-action: write .omo/plans/update-agents-md-systemd.md
approach: Replace AGENTS.md Commands section with systemd-based service management docs; minor backend section update
---

# Draft: update-agents-md-systemd

## Components (topology ledger)

- `AGENTS.md` Commands section replacement (lines 16-33) — single file edit

## Findings (cited - path:lines)

- `systemctl list-units` shows 2 services: `datagov-api.service` (inactive) + `datagov-frontend.service` (active/running)
- `systemctl cat datagov-api.service` — prebuilt binary at `/opt/datagov/bin/datagov-api`, working dir `/data/DataGov`, `Restart=on-failure`
- `systemctl cat datagov-frontend.service` — `npm run dev -- --host 0.0.0.0 --port 5174`, HTTPS via `.cert/`
- Frontend currently running since Jun 24, uptime 1d12h; API stopped 32min ago
- AGENTS.md current Commands (lines 16-33) has manual `npm run dev` + `npx.cmd vite build` — no systemd mention

## Decisions

- Replace the Commands section entirely with systemd-based commands
- Keep `npx vite build` for build validation (not systemd-dependent)
- Add Go rebuild command reference
- Remove MSW HTTPS gotcha (no longer relevant after mock exit)
- Add systemd log/viewing commands (journalctl)

## Scope IN

- Replace AGENTS.md `## Commands` section (lines 16-33) with systemd service management docs
- Update Known Gotchas (line 379, MSW HTTPS) to reflect systemd/mock-exit reality
- Add build validation + Go recompile reference

## Scope OUT (Must NOT have)

- Do not modify Frontend/Backend architecture sections
- Do not add systemd unit file contents verbatim
- Do not remove existing build validation commands
- Do not change anything outside the Commands + Known Gotchas sections

## Approval gate

status: awaiting-approval
