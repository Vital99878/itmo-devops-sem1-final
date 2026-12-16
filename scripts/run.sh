#!/usr/bin/env bash
set -euo pipefail

project_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)

# Only the server address goes to stdout. Keep deployment logs on stderr.
deploy_remote() {
  local server_ip="$1" ssh_key="$2" octet
  local target="${DEPLOY_USER:-ubuntu}@$server_ip"
  local remote_dir=itmo-devops-sem1-final
  local -a octets
  local -a options=(-i "$ssh_key" -o IdentitiesOnly=yes -o ConnectTimeout=10 -o "Port=${DEPLOY_PORT:-22}")

  if [[ ! "$server_ip" =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ || ! -f "$ssh_key" || ! -r "$ssh_key" ]]; then
    echo "Expected the server IPv4 address and a readable SSH key file." >&2
    return 2
  fi
  IFS=. read -r -a octets <<< "$server_ip"
  for octet in "${octets[@]}"; do
    (( 10#$octet <= 255 )) || { echo "Invalid IPv4 address." >&2; return 2; }
  done

  echo "[deploy] Copying project files..." >&2
  ssh "${options[@]}" "$target" mkdir -p "$remote_dir/scripts" >&2
  scp "${options[@]}" "$project_dir"/*.go "$project_dir/go.mod" "$project_dir/go.sum" \
    "$target:$remote_dir/" >&2
  scp "${options[@]}" "$project_dir/scripts/"{prepare,run}.sh "$target:$remote_dir/scripts/" >&2

  # The remote script receives no deployment arguments, so it only runs locally.
  ssh "${options[@]}" "$target" bash -se -- "$remote_dir" >&2 <<'REMOTE'
cd "$1"
bash scripts/prepare.sh --remote </dev/null
REDEPLOY=1 bash scripts/run.sh </dev/null
REMOTE

  # Also check that the process survived the end of the deployment SSH session.
  ssh "${options[@]}" "$target" \
    'reply=$(curl -fsS --max-time 5 http://127.0.0.1:8080/healthz) && test "$reply" = ok' >&2
  printf '%s\n' "$server_ip"
}

case "$#" in
  0) ;;
  2) deploy_remote "$1" "$2"; exit 0 ;;
  *) echo "Usage: $0 [SERVER_IP SSH_KEY_PATH]" >&2; exit 2 ;;
esac

cd "$project_dir"
export APP_PORT="${APP_PORT:-8080}"
export GOTOOLCHAIN="${GOTOOLCHAIN:-auto}"
export PATH="$PATH:/snap/bin:/usr/sbin"
mkdir -p .build
binary="$PWD/.build/price-api"
pid_file="$binary.pid"
health_url="http://127.0.0.1:$APP_PORT/healthz"

# Serialize restarts. The background service must not inherit the lock.
exec 9>.build/run.lock
flock -n 9 || { echo "[run] Another launch is in progress." >&2; exit 1; }

is_ready() {
  local reply
  [[ "/proc/$1/exe" -ef "$binary" ]] &&
    reply=$(curl -fs --max-time 1 "$health_url") &&
    [[ "$reply" == ok && "/proc/$1/exe" -ef "$binary" ]]
}

stop_api() {
  echo "[run] Stopping PID $1..."
  start-stop-daemon --stop --pid "$1" --exec "$binary" --retry=TERM/10 || return 1
  rm -f "$pid_file"
}

start_api() {
  local pid attempt
  if (: <"/dev/tcp/127.0.0.1/$APP_PORT") 2>/dev/null; then
    echo "[run] Port $APP_PORT is already in use." >&2
    return 1
  fi
  echo "[run] Starting on port $APP_PORT..."
  nohup "$binary" > "$binary.log" 2>&1 < /dev/null 9>&- &
  pid=$!
  echo "$pid" > "$pid_file"
  for ((attempt=0; attempt<60; attempt++)); do
    if is_ready "$pid"; then
      echo "[run] Application is ready (PID $pid)."
      return 0
    fi
    kill -0 "$pid" 2>/dev/null || break
    sleep 0.25
  done

  echo "[run] Startup failed. See $binary.log" >&2
  tail -n 20 "$binary.log" >&2
  if [[ "/proc/$pid/exe" -ef "$binary" ]]; then
    stop_api "$pid" || return 1
  else
    rm -f "$pid_file"
  fi
  return 1
}

old_pid=""
if [[ -s "$pid_file" ]]; then
  pid=$(<"$pid_file")
  if [[ "$pid" =~ ^[1-9][0-9]*$ && -d "/proc/$pid" ]]; then
    if [[ ! "/proc/$pid/exe" -ef "$binary" ]]; then
      echo "[run] PID $pid belongs to another process. Check $pid_file." >&2
      exit 1
    fi
    old_pid="$pid"
  fi
fi

if [[ -n "$old_pid" && "${REDEPLOY:-0}" != 1 ]]; then
  is_ready "$old_pid" || { echo "[run] Existing service is unhealthy." >&2; exit 1; }
  echo "[run] Application already running, PID $old_pid"
  exit 0
fi

# The SCP copy has no Git metadata. Build it the same way as the local checkout.
echo "[run] Building application..."
go build -buildvcs=false -o "$binary.next" .
if [[ -n "$old_pid" ]]; then
  ln -f "$binary" "$binary.previous"
  stop_api "$old_pid"
fi
mv -f "$binary.next" "$binary"

if ! start_api; then
  if [[ -n "$old_pid" && ! -s "$pid_file" ]]; then
    echo "[run] Restoring the previous binary..." >&2
    if [[ -f "$binary.log" ]]; then mv -f "$binary.log" "$binary.failed.log"; fi
    mv -f "$binary.previous" "$binary"
    start_api || echo "[run] Rollback failed." >&2
  fi
  exit 1
fi
