#!/bin/bash
# Full gate for a wave: every step runs alone through heavy.sh, all are attempted, summary at the end.
# usage: gate.sh
set -u
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
H=$ROOT/scripts/dev/heavy.sh
export PLAYWRIGHT_BROWSERS_PATH=${PLAYWRIGHT_BROWSERS_PATH:-$HOME/Library/Caches/ms-playwright}
summary=
step() {
  local name=$1; shift
  "$@"
  local rc=$?
  summary="$summary$name=$rc "
}
step backend-static bash "$H" backend-static 900 600 -- bash -c "cd '$ROOT/backend' && make gen-check vet lint"
step frontend-static bash "$H" frontend-static 900 300 -- bash -c "cd '$ROOT/frontend' && npm run lint && npm run typecheck && npm run gen:api:check && npm test"
step gotest bash "$ROOT/scripts/dev/gotest.sh" "$ROOT"
# The race build cache is over 1 GB; drop it when the disk is too tight for e2e.
[ "$(df -m "$HOME" | awk 'NR==2{print $4}')" -lt 2000 ] && (cd "$ROOT/backend" && go clean -cache)
step e2e bash "$ROOT/scripts/dev/e2e.sh"
step traceability bash "$H" traceability 300 0 -- bash -c "cd '$ROOT/backend' && make traceability"
echo "GATE $summary"
case $summary in *=[1-9]*) exit 1 ;; esac
