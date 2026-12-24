#!/bin/bash
# usage: gotest.sh <repo-root> [go test args...]   (default args: ./...)
# Runs go test -race against the owner's local Postgres container via TESTPG_DSN; creds stay in shell variables.
[ -z "${HEAVY_HELD:-}" ] && exec bash "$(dirname "$0")/heavy.sh" gotest 1800 600 -- bash "$0" "$@"
root=$1; shift
E=$(docker inspect local-postgresql-1 --format '{{range .Config.Env}}{{println .}}{{end}}')
U=$(echo "$E" | sed -n 's/^POSTGRES_USER=//p'); P=$(echo "$E" | sed -n 's/^POSTGRES_PASSWORD=//p')
export TESTPG_DSN="postgres://${U:-postgres}:${P}@localhost:6432/postgres?sslmode=disable"
cd "$root/backend" && go test -race -count=1 -p 1 "${@:-./...}"
