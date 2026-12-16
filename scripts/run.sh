#!/usr/bin/env bash
set -euo pipefail

deploy_remote() {
  local server_ip="$1"
  local ssh_key="$2"

  if [[ -z "$server_ip" || ! -f "$ssh_key" || ! -r "$ssh_key" ]]; then
    echo "Нужны IP сервера и читаемый файл SSH-ключа" >&2
    return 2
  fi

    local target="ubuntu@$server_ip"
    local remote_dir="itmo-devops-sem1-final"
    local project_dir
    project_dir="$(dirname "${BASH_SOURCE[0]}")/.."

    # Создание директории на ВМ
    ssh -i "$ssh_key" -o IdentitiesOnly=yes "$target" "mkdir -p $remote_dir"

    # Передача файлов проекта
    scp -i "$ssh_key" -o IdentitiesOnly=yes -r \
      "$project_dir"/*.go "$project_dir/go.mod" "$project_dir/go.sum" \
      "$project_dir/scripts" "$target:$remote_dir/"

    # Подготовка окружения проекта на удалённом сервере
    echo "[deploy] Preparing remote environment..." >&2

    ssh -i "$ssh_key" -o IdentitiesOnly=yes "$target" \
      "bash '$remote_dir/scripts/prepare.sh'" >&2

    # Сборка и запуск приложения на ВМ
    ssh -i "$ssh_key" -o IdentitiesOnly=yes "$target" \
      "bash '$remote_dir/scripts/run.sh'" >&2

    # Сборка и запуск приложения на ВМ
    ssh -i "$ssh_key" -o IdentitiesOnly=yes "$target" \
      "REDEPLOY=1 bash '$remote_dir/scripts/run.sh'" >&2
}

case "$#" in
  0) ;;  # Продолжаем локальный запуск ниже
  2)
    deploy_remote "$1" "$2"
    exit 0
    ;;
  *)
    echo "Использование: $0 [IP ПУТЬ_К_КЛЮЧУ]" >&2
    exit 2
    ;;
esac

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
