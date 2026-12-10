#!/bin/bash
# Booking Bid demo: database, tables, demo data, API on :8081, dashboard on :3000.
# Double-click in Finder, or run: bash scripts/demo-setup.command
# Demo password for every account: demo-password-1
REPO="$(cd "$(dirname "$0")/.." && pwd)"
LOG="$REPO/scripts/demo-setup.log"
: > "$LOG"
exec > >(tee -a "$LOG") 2>&1
export PATH="/opt/homebrew/bin:/usr/local/bin:/usr/local/go/bin:$HOME/go/bin:$PATH"
PW='demo-password-1'
step() { printf '\n==> %s\n' "$1"; }
fail() { printf '\nSTOPPED: %s\nLog: %s\n' "$1" "$LOG"; echo "RESULT=FAILED"; read -r -p "Press Enter to close"; exit 1; }

step "Checking tools"
for t in go migrate; do
  if ! command -v $t >/dev/null; then
    command -v brew >/dev/null || fail "$t is missing and Homebrew is not installed (https://brew.sh)"
    pkg=$t; [ $t = migrate ] && pkg=golang-migrate
    echo "Installing $pkg with Homebrew"; brew install $pkg || fail "brew install $pkg failed"
  fi
done
command -v node >/dev/null || fail "Node.js is not installed (https://nodejs.org)"
command -v docker >/dev/null || fail "docker command not found"
echo "go: $(go version)"; echo "migrate: $(migrate -version 2>&1)"; echo "node: $(node -v)"

step "Starting Docker"
if ! docker info >/dev/null 2>&1; then
  open -a Docker
  for i in $(seq 1 60); do docker info >/dev/null 2>&1 && break; sleep 2; done
fi
docker info >/dev/null 2>&1 || fail "Docker did not start. Open Docker Desktop and run this again."

step "Starting the database"
cd "$REPO/backend" || fail "backend folder not found"
docker compose -f deploy/docker/docker-compose.yml up -d || fail "docker compose up failed (is port 25432 in use?)"
for i in $(seq 1 30); do docker compose -f deploy/docker/docker-compose.yml exec -T postgres pg_isready -h 127.0.0.1 -U logistics -d logistics >/dev/null 2>&1 && break; sleep 2; done

step "Settings (.env)"
if [ ! -f .env ]; then cp .env.example .env; echo "Created backend/.env"; fi
if ! grep -q '^JWT_SECRET=.\{32,\}' .env; then
  secret=$(openssl rand -hex 32)
  if grep -q '^JWT_SECRET=' .env; then sed -i '' "s/^JWT_SECRET=.*/JWT_SECRET=$secret/" .env; else echo "JWT_SECRET=$secret" >> .env; fi
  echo "Generated JWT_SECRET"
fi
for kv in BID_MODE=ACCEPT_WITH_RATE BID_MAX_RESPONSES=3 BID_REQUEST_EXPIRY_MIN=60 BID_EXPIRY_MIN=15 BID_VEHICLE_INFO_HOURS=6 BID_EXPIRY_EVERY=1m; do
  grep -q "^${kv%%=*}=" .env || echo "$kv" >> .env
done
set -a; source .env; set +a

step "Creating tables"
# A demo database built before the merge has our old 000008/000009 (carrier_users exists, no addresses).
# Its version numbers now mean different migrations, so rebuild it from scratch; demo data is re-seeded below.
PSQL="docker compose -f deploy/docker/docker-compose.yml exec -T postgres psql -U logistics -d logistics -tAc"
if [ "$($PSQL "SELECT to_regclass('public.carrier_users') IS NOT NULL AND to_regclass('public.addresses') IS NULL" 2>/dev/null | tr -d '[:space:]')" = "t" ]; then
  echo "Demo database uses the old migration numbers; rebuilding it"
  $PSQL "DROP SCHEMA public CASCADE; CREATE SCHEMA public;" >/dev/null || fail "could not reset the demo database"
fi
make migrate-up || fail "migrations failed"

step "Admin and demo data"
ADMIN_EMAIL=admin@demo.ailogistic.in ADMIN_USERNAME=admin ADMIN_PASSWORD="$PW" make seed-admin || fail "seed-admin failed"
DEMO_PASSWORD="$PW" DEMO_RESET=true make seed-demo || fail "seed-demo failed"

step "Starting the API on port 8081"
lsof -ti tcp:8081 >/dev/null 2>&1 && { echo "Port 8081 busy, stopping the old process"; kill $(lsof -ti tcp:8081) 2>/dev/null; sleep 1; }
make build || fail "API build failed"
nohup ./bin/api > "$REPO/scripts/api.log" 2>&1 &
for i in $(seq 1 20); do curl -s localhost:8081/api/v1/config/bid >/dev/null 2>&1 && break; sleep 1; done
curl -s localhost:8081/api/v1/config/bid >/dev/null 2>&1 || fail "API did not start, see scripts/api.log"
echo "API is up"

step "Frontend: install and build"
cd "$REPO/frontend" || fail "frontend folder not found"
npm install || fail "npm install failed"
npm run build || fail "npm run build failed"

step "Starting the dashboard on port 3000"
lsof -ti tcp:3000 >/dev/null 2>&1 && { kill $(lsof -ti tcp:3000) 2>/dev/null; sleep 1; }
nohup npm run dev > "$REPO/scripts/frontend.log" 2>&1 &
for i in $(seq 1 40); do curl -s localhost:3000/login >/dev/null 2>&1 && break; sleep 1; done
open http://localhost:3000
echo
echo "RESULT=OK"
echo "Dashboard: http://localhost:3000   (password for every account: $PW)"
echo "  Dispatcher: dispatcher@demo.ailogistic.in"
echo "  Vendors:    northline@demo.ailogistic.in, blueaxle@demo.ailogistic.in"
echo "  Admin:      admin@demo.ailogistic.in"
echo "API and dashboard keep running after you close this window."
echo "To stop them: kill \$(lsof -ti tcp:8081) \$(lsof -ti tcp:3000)"
