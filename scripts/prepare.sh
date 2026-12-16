#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
export PATH="$PATH:/snap/bin:/usr/sbin"
export GOTOOLCHAIN="${GOTOOLCHAIN:-auto}"
export POSTGRES_HOST="${POSTGRES_HOST:-localhost}"
export POSTGRES_PORT="${POSTGRES_PORT:-5432}"
export POSTGRES_USER="${POSTGRES_USER:-validator}"
export POSTGRES_PASSWORD="${POSTGRES_PASSWORD:-val1dat0r}"
export POSTGRES_DB="${POSTGRES_DB:-project-sem-1}"
export PGPASSWORD="$POSTGRES_PASSWORD"

# Only the explicit remote mode can install system packages on the teaching VM.
prepare_ubuntu() {
  local -a packages=() root=()
  if (( EUID != 0 )); then root=(sudo -n); fi
  if ! command -v go >/dev/null; then packages+=(golang-go ca-certificates); fi
  if ! command -v curl >/dev/null; then packages+=(curl); fi
  if ! command -v psql >/dev/null; then packages+=(postgresql-client); fi
  if ! pg_isready -q -h "$POSTGRES_HOST" -p "$POSTGRES_PORT" 2>/dev/null &&
     ! compgen -G '/usr/lib/postgresql/*/bin/postgres' >/dev/null; then
    packages+=(postgresql)
  fi
  if (( ${#packages[@]} )); then
    echo "[prepare] Installing: ${packages[*]}"
    "${root[@]}" apt-get update
    "${root[@]}" env DEBIAN_FRONTEND=noninteractive apt-get install -y "${packages[@]}"
  fi
  if ! pg_isready -q -h "$POSTGRES_HOST" -p "$POSTGRES_PORT"; then
    "${root[@]}" service postgresql start
    for ((attempt=0; attempt<30; attempt++)); do
      pg_isready -q -h "$POSTGRES_HOST" -p "$POSTGRES_PORT" && return 0
      sleep 1
    done
    echo "[prepare] PostgreSQL did not become ready." >&2
    return 1
  fi
}

case "${1:-}" in
  --remote) prepare_ubuntu ;;
  "") ;;
  *) echo "Usage: $0 [--remote]" >&2; exit 2 ;;
esac

for tool in go psql curl; do
  command -v "$tool" >/dev/null || { echo "[prepare] Missing: $tool" >&2; exit 1; }
done
echo "[prepare] Downloading Go dependencies..."
go mod download

db=(psql -X -w -v ON_ERROR_STOP=1 -h "$POSTGRES_HOST" -p "$POSTGRES_PORT"
    -U "$POSTGRES_USER" -d "$POSTGRES_DB")

# GitHub Actions already provides the role and database. Bootstrap a local
# PostgreSQL installation only when the teaching connection is unavailable.
if ! "${db[@]}" -tAc 'SELECT 1' >/dev/null 2>&1; then
  if [[ "$POSTGRES_HOST" != localhost && "$POSTGRES_HOST" != 127.0.0.1 ]] ||
     [[ "$POSTGRES_USER" != validator || "$POSTGRES_DB" != project-sem-1 || "$POSTGRES_PASSWORD" != val1dat0r ]]; then
    echo "[prepare] Cannot connect. Check the custom PostgreSQL settings." >&2
    exit 1
  fi

  echo "[prepare] Initializing the local teaching database..."
  if (( EUID == 0 )); then
    postgres_cmd=(runuser -u postgres --)
  elif [[ "${1:-}" == --remote ]]; then
    postgres_cmd=(sudo -n -u postgres)
  else
    postgres_cmd=(sudo -u postgres)
  fi
  "${postgres_cmd[@]}" psql -X -w -v ON_ERROR_STOP=1 -p "$POSTGRES_PORT" -d postgres <<'SQL'
SELECT 'CREATE ROLE validator LOGIN PASSWORD ''val1dat0r'''
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'validator')
\gexec
SELECT 'CREATE DATABASE "project-sem-1" OWNER validator'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'project-sem-1')
\gexec
SQL
fi

"${db[@]}" <<'SQL'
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
