#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

if ! command -v go >/dev/null 2>&1; then
  echo "Go is not installed. Install Go 1.23.3 or later." >&2
  exit 1
fi

echo "[prepare] Downloading Go dependencies..."
go mod download

if ! command -v psql >/dev/null 2>&1; then
  echo "psql not found. On Ubuntu run: sudo apt install postgresql postgresql-client" >&2
  exit 1
fi

export POSTGRES_HOST="${POSTGRES_HOST:-localhost}"
export POSTGRES_PORT="${POSTGRES_PORT:-5432}"
export POSTGRES_USER="${POSTGRES_USER:-validator}"
export POSTGRES_PASSWORD="${POSTGRES_PASSWORD:-val1dat0r}"
export POSTGRES_DB="${POSTGRES_DB:-project-sem-1}"
export PGPASSWORD="$POSTGRES_PASSWORD"

check_connection() {
  psql -X -w -h "$POSTGRES_HOST" -p "$POSTGRES_PORT" -U "$POSTGRES_USER" \
    -d "$POSTGRES_DB" -tAc 'SELECT 1' >/dev/null 2>&1
}

# On a fresh local Ubuntu PostgreSQL installation, create the teaching role/DB.
# GitHub Actions already provides both through its PostgreSQL service.
if ! check_connection; then
  if [[ "$POSTGRES_HOST" != "localhost" && "$POSTGRES_HOST" != "127.0.0.1" ]]; then
    echo "Cannot connect to remote PostgreSQL $POSTGRES_HOST:$POSTGRES_PORT" >&2
    exit 1
  fi
  echo "[prepare] Trying to initialize the local teaching database..."
  if [[ "$(id -u)" == 0 ]]; then
    postgres_cmd=(runuser -u postgres --)
  elif command -v sudo >/dev/null 2>&1; then
    postgres_cmd=(sudo -u postgres)
  else
    echo "Run PostgreSQL locally and create user/database validator/project-sem-1." >&2
    exit 1
  fi
  if ! "${postgres_cmd[@]}" psql -tAc "SELECT 1 FROM pg_roles WHERE rolname='validator'" | grep -q '^1$'; then
    "${postgres_cmd[@]}" psql -v ON_ERROR_STOP=1 -c "CREATE ROLE validator LOGIN PASSWORD 'val1dat0r';"
  fi
  if ! "${postgres_cmd[@]}" psql -tAc "SELECT 1 FROM pg_database WHERE datname='project-sem-1'" | grep -q '^1$'; then
    "${postgres_cmd[@]}" createdb -O validator 'project-sem-1'
  fi
  if ! check_connection; then
    echo "PostgreSQL connection still failed; verify that the service is running." >&2
    exit 1
  fi
fi

psql -X -w -v ON_ERROR_STOP=1 -h "$POSTGRES_HOST" -p "$POSTGRES_PORT" \
  -U "$POSTGRES_USER" -d "$POSTGRES_DB" <<'SQL'
CREATE TABLE IF NOT EXISTS prices (
    entry_id BIGSERIAL PRIMARY KEY,
    id BIGINT NOT NULL,
    name TEXT NOT NULL,
    category TEXT NOT NULL,
    price NUMERIC(18, 2) NOT NULL,
    create_date DATE NOT NULL
);
SQL

echo "[prepare] Database and table 'prices' are ready."
