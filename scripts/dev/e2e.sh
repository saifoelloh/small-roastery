#!/bin/bash
# Runs the Playwright e2e suite against a throwaway database on the local Postgres container.
# usage: e2e.sh <spec-args...>
set -u
# One heavy job at a time: re-run under heavy.sh unless already inside it.
if [ -z "${HEAVY_HELD:-}" ]; then
  C=$HOME/.hermes/cache/scratch
  HEAVY_WATCH="$C/pw-out.txt $C/web-build.log" exec bash "$(dirname "$0")/heavy.sh" e2e 1800 600 -- bash "$0" "$@"
fi
ROOT=/Users/ekuid/Documents/saipul/small-roastery
S=/Users/ekuid/.hermes/cache/scratch
E=$(docker inspect local-postgresql-1 --format '{{range .Config.Env}}{{println .}}{{end}}')
U=$(echo "$E" | sed -n 's/^POSTGRES_USER=//p'); P=$(echo "$E" | sed -n 's/^POSTGRES_PASSWORD=//p')
BASE="postgres://${U:-postgres}:${P}@localhost:6432"
DB=roastery_e2e
cleanup() {
  trap '' INT TERM HUP
  [ -n "${API_PID:-}" ] && kill "$API_PID" 2>/dev/null
  [ -n "${WEB_PID:-}" ] && pkill -P "$WEB_PID" 2>/dev/null; [ -n "${WEB_PID:-}" ] && kill "$WEB_PID" 2>/dev/null
  lsof -tiTCP:3100 -sTCP:LISTEN 2>/dev/null | xargs -r kill 2>/dev/null
  docker exec local-postgresql-1 psql -U "${U:-postgres}" -d postgres -qc "DROP DATABASE IF EXISTS $DB WITH (FORCE)" >/dev/null 2>&1
  echo "cleanup done"
}
trap cleanup EXIT
docker exec local-postgresql-1 psql -U "${U:-postgres}" -d postgres -qc "DROP DATABASE IF EXISTS $DB WITH (FORCE)" -c "CREATE DATABASE $DB" || exit 1
export DATABASE_URL="$BASE/$DB?sslmode=disable"
cd $ROOT/backend && go build -o $S/server-e2e ./cmd/server || exit 1
$S/server-e2e migrate >/dev/null || exit 1
$S/server-e2e admin-create --email e2e@roastery.id > $S/admin-out.txt 2>&1 || exit 1
PW=$(sed -n 's/^Password (shown once): //p' $S/admin-out.txt | head -1)
[ -z "$PW" ] && { echo "no admin password parsed"; exit 1; }
export E2E_ADMIN_EMAIL=e2e@roastery.id E2E_ADMIN_PASSWORD="$PW"
API_ADDR=:18080 COOKIE_SECURE=false ORDER_RATE_LIMIT_PER_HOUR=1000 $S/server-e2e api > $S/api-e2e.log 2>&1 &
API_PID=$!
cd $ROOT/frontend
export API_ORIGIN=http://127.0.0.1:18080 E2E_BASE_URL=http://127.0.0.1:3100 SITE_URL=http://127.0.0.1:3100
# flow specs run the real worker binary and move payment deadlines with this psql command
export E2E_SERVER_BIN=$S/server-e2e E2E_PSQL="docker exec -i local-postgresql-1 psql -U ${U:-postgres} -d $DB -v ON_ERROR_STOP=1 -X -q -At"
npm run build > $S/web-build.log 2>&1 || { echo "build failed"; tail -20 $S/web-build.log; exit 1; }
npx next start -p 3100 > $S/web-e2e.log 2>&1 &
WEB_PID=$!
for i in $(seq 1 60); do curl -fs http://127.0.0.1:3100/api/health >/dev/null 2>&1 && break; sleep 2; done
curl -fs http://127.0.0.1:3100/api/health || { echo "stack not up"; tail -5 $S/api-e2e.log $S/web-e2e.log; exit 1; }
echo
if [ -n "${DEBUG_LOGIN:-}" ]; then
  for base in http://127.0.0.1:18080 http://127.0.0.1:3100; do
    printf '%s -> ' "$base"
    curl -s -o $S/login-body.txt -w '%{http_code}' -X POST "$base/api/admin/login" -H 'Content-Type: application/json' -d "{\"email\":\"e2e@roastery.id\",\"password\":\"$PW\"}"
    echo " body: $(head -c 120 $S/login-body.txt | sed 's/"csrf_token":"[^"]*"/"csrf_token":"…"/')"
  done
  exit 0
fi
npx playwright test "$@" > $S/pw-out.txt 2>&1; rc=$?; echo "playwright exit=$rc"; tail -8 $S/pw-out.txt
[ -n "${DEBUG_CMD:-}" ] && eval "$DEBUG_CMD"
exit $rc
