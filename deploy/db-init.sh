#!/bin/sh
# db-init: bootstrap role & database inti "eventbem" secara idempoten (PLAN §8.3).
# Dijalankan one-shot oleh compose memakai image postgres, sebagai superuser postgres.
# Password hanya dikirim lewat variabel psql (-v) dan TIDAK pernah dicetak.
set -eu

: "${PGHOST:=postgres}"
: "${PGPORT:=5432}"
: "${PGUSER:=postgres}"
export PGHOST PGPORT PGUSER

missing=""
for name in PGPASSWORD EVENTBEM_OWNER_PASSWORD EVENTBEM_APP_PASSWORD; do
  eval "val=\${$name:-}"
  if [ -z "$val" ]; then
    missing="$missing $name"
  fi
done
unset val
if [ -n "$missing" ]; then
  echo "db-init: variabel wajib kosong:$missing" >&2
  exit 1
fi

i=0
until pg_isready -q -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d postgres; do
  i=$((i + 1))
  if [ "$i" -ge 60 ]; then
    echo "db-init: postgres tidak siap setelah 60 detik" >&2
    exit 1
  fi
  sleep 1
done

psql -X -q -v ON_ERROR_STOP=1 -d postgres \
  -v owner_pw="$EVENTBEM_OWNER_PASSWORD" \
  -v app_pw="$EVENTBEM_APP_PASSWORD" <<'SQL'
\set VERBOSITY terse
\set SHOW_CONTEXT never
-- Jangan sampai statement berisi password masuk log server walau gagal.
SET log_statement = 'none';
SET log_min_error_statement = 'panic';

SELECT 'CREATE ROLE eventbem_owner'
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eventbem_owner') \gexec
SELECT format('ALTER ROLE eventbem_owner WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD %L', :'owner_pw') \gexec

SELECT 'CREATE ROLE eventbem_app'
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eventbem_app') \gexec
SELECT format('ALTER ROLE eventbem_app WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD %L', :'app_pw') \gexec

SELECT 'CREATE DATABASE eventbem OWNER eventbem_owner'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'eventbem') \gexec
ALTER DATABASE eventbem OWNER TO eventbem_owner;
REVOKE ALL ON DATABASE eventbem FROM PUBLIC;
GRANT CONNECT ON DATABASE eventbem TO eventbem_app;
SQL

echo "db-init: role eventbem_owner/eventbem_app dan database eventbem siap"
