#!/bin/sh
# absensi-db-init: least privilege untuk DB sistem mitra "absensi" (temuan SEC-ABS-DB).
# Dijalankan one-shot oleh compose sebagai superuser bootstrap absensi-db. Membuat role
# absensi_owner (pemilik DB, khusus migrasi) dan absensi_app (runtime: SELECT/INSERT/UPDATE),
# lalu memindahkan kepemilikan objek yang sudah ada. Idempoten. Password tidak pernah dicetak.
set -eu

: "${PGHOST:=absensi-db}"
: "${PGPORT:=5432}"
: "${PGUSER:=absensi}"
export PGHOST PGPORT PGUSER

missing=""
for name in PGPASSWORD ABSENSI_DB_OWNER_PASSWORD ABSENSI_DB_APP_PASSWORD; do
  eval "val=\${$name:-}"
  if [ -z "$val" ]; then
    missing="$missing $name"
  fi
done
unset val
if [ -n "$missing" ]; then
  echo "absensi-db-init: variabel wajib kosong:$missing" >&2
  exit 1
fi

i=0
until pg_isready -q -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d absensi; do
  i=$((i + 1))
  if [ "$i" -ge 60 ]; then
    echo "absensi-db-init: absensi-db tidak siap setelah 60 detik" >&2
    exit 1
  fi
  sleep 1
done

psql -X -q -v ON_ERROR_STOP=1 -d absensi \
  -v owner_pw="$ABSENSI_DB_OWNER_PASSWORD" \
  -v app_pw="$ABSENSI_DB_APP_PASSWORD" <<'SQL'
\set VERBOSITY terse
\set SHOW_CONTEXT never
SET log_statement = 'none';
SET log_min_error_statement = 'panic';

SELECT 'CREATE ROLE absensi_owner'
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'absensi_owner') \gexec
SELECT format('ALTER ROLE absensi_owner WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD %L', :'owner_pw') \gexec

SELECT 'CREATE ROLE absensi_app'
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'absensi_app') \gexec
SELECT format('ALTER ROLE absensi_app WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD %L', :'app_pw') \gexec

ALTER DATABASE absensi OWNER TO absensi_owner;
REVOKE ALL ON DATABASE absensi FROM PUBLIC;
GRANT CONNECT ON DATABASE absensi TO absensi_app;

-- Objek yang dibuat sebelum role owner ada (dulu oleh superuser) dipindahkan ke absensi_owner.
DO $$
DECLARE r record;
BEGIN
  FOR r IN
    SELECT c.relname, c.relkind
    FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p', 'v', 'm')
      AND pg_get_userbyid(c.relowner) <> 'absensi_owner'
  LOOP
    IF r.relkind = 'v' THEN
      EXECUTE format('ALTER VIEW public.%I OWNER TO absensi_owner', r.relname);
    ELSIF r.relkind = 'm' THEN
      EXECUTE format('ALTER MATERIALIZED VIEW public.%I OWNER TO absensi_owner', r.relname);
    ELSE
      EXECUTE format('ALTER TABLE public.%I OWNER TO absensi_owner', r.relname);
    END IF;
  END LOOP;
END $$;

GRANT USAGE ON SCHEMA public TO absensi_app;
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA public TO absensi_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO absensi_app;
ALTER DEFAULT PRIVILEGES FOR ROLE absensi_owner IN SCHEMA public GRANT SELECT, INSERT, UPDATE ON TABLES TO absensi_app;
ALTER DEFAULT PRIVILEGES FOR ROLE absensi_owner IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO absensi_app;
SQL

echo "absensi-db-init: role absensi_owner/absensi_app siap, kepemilikan objek dipindahkan"
