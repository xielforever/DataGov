#!/usr/bin/env bash
# scripts/dev-up.sh
# One-shot local dev bootstrap for the DataGov monorepo (frontend + Go backend).
#
# Handles the host-specific traps that block a clean `go run` / `npm run dev`:
#   1. The Go toolchain is installed at /usr/local/go/bin but not on $PATH here.
#   2. The default Go module proxy (proxy.golang.org) is unreachable from this
#      host; we fall back to goproxy.cn. (Also persisted via `go env -w GOPROXY`.)
#   3. Port 8080 is occupied by an unrelated embedding service
#      (/opt/lineage/bge/server.py), so the API runs on $DATAGOV_API_PORT
#      (default 8091, taken from .env.local) and the vite proxy follows it via
#      $VITE_BACKEND_TARGET.
#
# Usage:
#   scripts/dev-up.sh            # start backend (background) + frontend (fg)
#   scripts/dev-up.sh backend    # start backend only
#   scripts/dev-up.sh frontend   # start frontend only
#   scripts/dev-up.sh stop       # stop background processes started here
#
# Requires a populated .env.local (see .env.example) with real DB/Redis creds.

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

# --- 1. Put Go on PATH if it is installed but not yet discoverable -------------
if ! command -v go >/dev/null 2>&1; then
  for candidate in /usr/local/go/bin "$HOME/go/bin" /usr/lib/go/bin; do
    if [ -x "$candidate/go" ]; then
      export PATH="$candidate:$PATH"
      break
    fi
  done
fi
if ! command -v go >/dev/null 2>&1; then
  echo "[dev-up] Go toolchain not found. Install Go 1.22+ or add it to PATH." >&2
  exit 1
fi

# --- 2. Ensure a reachable module proxy ----------------------------------------
# proxy.golang.org times out on this host; prefer goproxy.cn, then direct.
case "$(go env GOPROXY)" in
  *goproxy.cn*) ;;
  *) go env -w GOPROXY=https://goproxy.cn,direct ;;
esac

# Load .env.local so DATAGOV_API_PORT / VITE_BACKEND_TARGET / DB creds are present.
if [ -f "$REPO_ROOT/.env.local" ]; then
  set -a
  # shellcheck disable=SC1091
  . "$REPO_ROOT/.env.local"
  set +a
fi

DATAGOV_API_PORT="${DATAGOV_API_PORT:-8091}"
API_ADDR="127.0.0.1:${DATAGOV_API_PORT}"
PID_DIR="$REPO_ROOT/.run"
mkdir -p "$PID_DIR"

stop_pid_file() {
  local name="$1"
  local file="$PID_DIR/$name.pid"
  if [ -f "$file" ]; then
    local pid
    pid="$(cat "$file")"
    if kill -0 "$pid" 2>/dev/null; then
      kill "$pid" 2>/dev/null || true
      sleep 1
      kill -9 "$pid" 2>/dev/null || true
    fi
    rm -f "$file"
  fi
}

# Start a command in its own session so we can reliably tear down the whole
# process tree (go run -> compiled binary, npm run dev -> vite) on stop.
start_in_session() {
  local name="$1"; shift
  local out="$PID_DIR/$name.log"
  setsid bash -c "$*" >"$out" 2>&1 &
  # $! is the setsid wrapper; the new session's PGID equals the wrapper's pid.
  echo $! >"$PID_DIR/$name.pid"
}

stop_pid_file() {
  local name="$1"
  local file="$PID_DIR/$name.pid"
  if [ -f "$file" ]; then
    local pgid
    pgid="$(cat "$file")"
    # Kill the whole process group, then the leader, covering forked children
    # (the compiled datagov-api binary, vite worker, etc.).
    kill -- -"$pgid" 2>/dev/null || true
    sleep 1
    kill -9 -- -"$pgid" 2>/dev/null || true
    rm -f "$file"
  fi
}

# Fallback: anything still bound to a known dev port gets reclaimed.
kill_port() {
  local port="$1"
  local pids
  pids=$(ss -ltnp 2>/dev/null | grep ":$port " | grep -oE 'pid=[0-9]+' | cut -d= -f2 | sort -u)
  [ -n "$pids" ] && kill $pids 2>/dev/null || true
}

case "${1:-all}" in
  stop)
    stop_pid_file backend
    stop_pid_file frontend
    # Belt and suspenders: clear stragglers still holding the dev ports.
    sleep 1
    kill_port "$DATAGOV_API_PORT"
    kill_port 5174
    echo "[dev-up] stopped."
    ;;

  backend)
    echo "[dev-up] starting backend on $API_ADDR ..."
    start_in_session backend "cd $REPO_ROOT && exec go run ./backend/cmd/datagov-api"
    # Wait until the port is actually listening (max ~30s for first compile).
    for _ in $(seq 1 60); do
      if curl -sf "http://$API_ADDR/api/v1/health" >/dev/null 2>&1; then
        echo "[dev-up] backend ready: http://$API_ADDR/api/v1/health"
        exit 0
      fi
      if ! kill -0 "$(cat "$PID_DIR/backend.pid")" 2>/dev/null; then
        echo "[dev-up] backend exited early. Log:" >&2
        cat "$PID_DIR/backend.log" >&2
        exit 1
      fi
      sleep 0.5
    done
    echo "[dev-up] backend did not become ready in 30s. Log:" >&2
    tail -20 "$PID_DIR/backend.log" >&2
    exit 1
    ;;

  frontend)
    echo "[dev-up] starting frontend (vite) ..."
    # node_modules must exist (CI hosts sometimes skip devDependencies).
    if [ ! -d "$REPO_ROOT/node_modules" ]; then
      echo "[dev-up] node_modules missing; running npm install ..."
      npm install --no-audit --no-fund
    fi
    start_in_session frontend "cd $REPO_ROOT && exec npm run dev -- --host 0.0.0.0 --port 5174"
    # vite 在 .cert/ 存在时启用 HTTPS（自签），就绪检查需 -k 跳过证书校验、用 https。
    # 探测时 http/https 都试，兼容未配证书的纯 HTTP 环境。
    for _ in $(seq 1 40); do
      if curl -skf "https://127.0.0.1:5174/" >/dev/null 2>&1 || curl -sf "http://127.0.0.1:5174/" >/dev/null 2>&1; then
        if [ -f "$REPO_ROOT/.cert/cert.pem" ]; then
          echo "[dev-up] frontend ready: https://10.40.64.101:5174/ (HTTPS, LAN)"
        else
          echo "[dev-up] frontend ready: http://127.0.0.1:5174/ (and via LAN IP)"
        fi
        exit 0
      fi
      if ! kill -0 "$(cat "$PID_DIR/frontend.pid")" 2>/dev/null; then
        echo "[dev-up] frontend exited early. Log:" >&2
        cat "$PID_DIR/frontend.log" >&2
        exit 1
      fi
      sleep 0.5
    done
    echo "[dev-up] frontend did not become ready. Log:" >&2
    tail -20 "$PID_DIR/frontend.log" >&2
    exit 1
    ;;

  all|"")
    bash "$0" backend
    bash "$0" frontend
    echo
    echo "[dev-up] dev stack is up:"
    echo "  frontend : http://127.0.0.1:5174/   (proxy -> $API_ADDR)"
    echo "  backend  : http://$API_ADDR/api/v1/health"
    echo "  logs     : $PID_DIR/{backend,frontend}.log"
    echo "  stop     : bash $0 stop"
    ;;

  *)
    echo "usage: $0 [backend|frontend|all|stop]" >&2
    exit 2
    ;;
esac
