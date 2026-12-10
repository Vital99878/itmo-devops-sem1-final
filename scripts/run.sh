#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

export APP_PORT="${APP_PORT:-8080}"
mkdir -p .build

if [[ -f .build/price-api.pid ]] && kill -0 "$(cat .build/price-api.pid)" 2>/dev/null; then
  echo "Application already running, PID $(cat .build/price-api.pid)"
  exit 0
fi

echo "[run] Building application..."
go build -o .build/price-api .

echo "[run] Starting on port $APP_PORT..."
nohup .build/price-api > .build/price-api.log 2>&1 < /dev/null &
process_id=$!
echo "$process_id" > .build/price-api.pid

for attempt in $(seq 1 30); do
  if curl --silent --fail "http://127.0.0.1:$APP_PORT/healthz" >/dev/null; then
    echo "[run] Application is ready (PID $process_id)."
    exit 0
  fi
  if ! kill -0 "$process_id" 2>/dev/null; then
    break
  fi
  sleep 1
done

echo "Application did not become ready; logs:" >&2
cat .build/price-api.log >&2
exit 1
