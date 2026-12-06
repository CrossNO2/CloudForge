#!/bin/sh
set -eu

export PGPASSWORD="${POSTGRES_PASSWORD:?POSTGRES_PASSWORD is required}"
PGHOST="${POSTGRES_HOST:-postgres}"
PGPORT="${POSTGRES_PORT:-5432}"
PGUSER="${POSTGRES_USER:?POSTGRES_USER is required}"

wait_for_db() {
  db="$1"
  until pg_isready -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$db" >/dev/null 2>&1; do
    echo "Waiting for database $db..."
    sleep 1
  done
}

apply_migrations() {
  db="$1"
  dir="$2"

  wait_for_db "$db"
  psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$db" -v ON_ERROR_STOP=1 -c \
    "CREATE TABLE IF NOT EXISTS schema_migrations (version BIGINT NOT NULL PRIMARY KEY, dirty BOOLEAN NOT NULL DEFAULT FALSE);" >/dev/null

  for file in "$dir"/*.up.sql; do
    [ -e "$file" ] || continue
    base="$(basename "$file")"
    ver="$(echo "$base" | sed -E 's/^0*([0-9]+)_.*/\1/')"
    already="$(psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$db" -Atc \
      "SELECT COUNT(*) FROM schema_migrations WHERE version = ${ver} AND dirty = FALSE;")"
    if [ "$already" -gt 0 ]; then
      echo "[$db] Skipping already-applied migration $base"
      continue
    fi

    echo "[$db] Applying migration $base"
    psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$db" -v ON_ERROR_STOP=1 -f "$file"
    psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$db" -v ON_ERROR_STOP=1 -c \
      "INSERT INTO schema_migrations (version, dirty) VALUES (${ver}, FALSE) ON CONFLICT (version) DO UPDATE SET dirty = FALSE;" >/dev/null
  done
}

apply_migrations "identity_db" "/migrations/identity"
apply_migrations "member_db" "/migrations/member"
apply_migrations "organization_db" "/migrations/organization"
apply_migrations "event_db" "/migrations/event"
apply_migrations "attendance_db" "/migrations/attendance"

if [ "${SEED_LOCAL_DATA:-false}" = "true" ] && [ -f /scripts/seed.sql ]; then
  echo "Applying synthetic local seed data..."
  psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d postgres -v ON_ERROR_STOP=1 -f /scripts/seed.sql
fi

echo "All database migrations complete."
