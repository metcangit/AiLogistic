#!/usr/bin/env bash
# Fresh demo data before each suite: empty the test database, apply every migration, seed the admin and the
# demo data, and (re)start the API. Needs psql, and the api, seed-admin and seed-demo binaries in $E2E_BIN.
set -euo pipefail
: "${E2E_DATABASE_URL:?set E2E_DATABASE_URL to a disposable database}"
: "${E2E_BIN:?set E2E_BIN to the folder with the api, seed-admin and seed-demo binaries}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PASSWORD="${E2E_PASSWORD:-demo-password-1}"
LOG="${E2E_API_LOG:-/tmp/e2e-api.log}"

pkill -f "$E2E_BIN/api" 2>/dev/null || true
psql "$E2E_DATABASE_URL" -v ON_ERROR_STOP=1 -q -c "SET client_min_messages = warning; DROP SCHEMA public CASCADE; CREATE SCHEMA public;" >/dev/null
for f in $(ls "$ROOT"/backend/internal/database/migrations/*.up.sql | sort); do
  psql "$E2E_DATABASE_URL" -v ON_ERROR_STOP=1 -q -f "$f" >/dev/null
done
DATABASE_URL="$E2E_DATABASE_URL" ADMIN_EMAIL=admin@demo.ailogistic.in ADMIN_USERNAME=admin ADMIN_PASSWORD="$PASSWORD" "$E2E_BIN/seed-admin" >/dev/null
DATABASE_URL="$E2E_DATABASE_URL" DEMO_PASSWORD="$PASSWORD" DEMO_RESET=true "$E2E_BIN/seed-demo" >/dev/null

# A new API process also clears the sign-in rate limit between suites.
DATABASE_URL="$E2E_DATABASE_URL" JWT_SECRET="${E2E_JWT_SECRET:-e2e-only-0123456789abcdef0123456789}" APP_PORT=8081 \
  COOKIE_SECURE=false CORS_ORIGINS="${E2E_BASE_URL:-http://localhost:3000}" nohup "$E2E_BIN/api" > "$LOG" 2>&1 &
for _ in $(seq 1 30); do curl -sf http://localhost:8081/healthz >/dev/null && exit 0; sleep 1; done
echo "API did not start; last lines of $LOG:" >&2; tail -20 "$LOG" >&2; exit 1
