#!/bin/bash
# One heavy job (browser, build, go test, mutation) at a time, killed when it hangs.
# usage: heavy.sh <name> <timeout_s> <stall_s> -- <command...>    stall_s 0 = no silence check
# HEAVY_WATCH: extra log files whose writes also count as progress.
# A job with an exit cleanup must start it with `trap '' INT TERM HUP`: it can be signalled twice.
set -u
[ $# -ge 5 ] && [ "$4" = "--" ] || { echo "usage: heavy.sh <name> <timeout_s> <stall_s> -- cmd..." >&2; exit 64; }
name=$1 timeout=$2 stall=$3; shift 4
S=${HEAVY_DIR:-$HOME/.hermes/cache/scratch/loop}
L=$S/heavy.lock
mkdir -p "$S"

free_mb=$(df -m "$HOME" | awk 'NR==2{print $4}')
if [ "$free_mb" -lt "${HEAVY_MIN_FREE_MB:-1500}" ]; then
  echo "heavy: only ${free_mb} MB free, refusing to start $name" >&2; exit 75
fi

waited=0
until mkdir "$L" 2>/dev/null; do
  holder=$(cat "$L/pid" 2>/dev/null)
  if [ -n "$holder" ] && ! kill -0 "$holder" 2>/dev/null; then
    # Only one waiter may clear a dead lock, or it could remove the next holder's fresh one.
    if mkdir "$L.reap" 2>/dev/null; then
      [ "$(cat "$L/pid" 2>/dev/null)" = "$holder" ] && rm -rf "$L"
      rmdir "$L.reap"
      continue
    fi
  fi
  [ "$waited" -eq 0 ] && echo "heavy: waiting for $(cat "$L/info" 2>/dev/null)" >&2
  [ "$waited" -ge "${HEAVY_WAIT_S:-1800}" ] && { echo "heavy: gave up waiting" >&2; exit 75; }
  sleep 2; waited=$((waited + 2))
done
echo $$ > "$L/pid"
start=$(date +%s)
echo "$name $start $timeout $stall" > "$L/info"

tree() { local c; for c in $(pgrep -P "$1"); do tree "$c"; done; echo "$1"; }
stop_job() {
  local all; all=$(tree "$pid")
  kill -TERM $all 2>/dev/null
  for _ in $(seq 1 30); do kill -0 $pid 2>/dev/null || break; sleep 1; done
  kill -KILL $all 2>/dev/null
}
pid=
trap 'rm -rf "$L"' EXIT
trap '[ -n "$pid" ] && { trap "" INT TERM HUP; stop_job; }; exit 143' INT TERM HUP

log=$S/$name.log
: > "$log"
echo "heavy: $name started (tail -f $log)"
set -m
# tee ignores the signals: if it died first, the job's cleanup would be cut off by SIGPIPE.
HEAVY_HELD=1 "$@" < /dev/null > >(trap '' INT TERM HUP; exec tee "$log") 2>&1 &
pid=$!
set +m

reason=
while kill -0 $pid 2>/dev/null; do
  sleep "${HEAVY_TICK_S:-5}"
  now=$(date +%s)
  [ $((now - start)) -ge "$timeout" ] && { reason=timeout; break; }
  [ "$stall" -eq 0 ] && continue
  last=$start
  for f in "$log" ${HEAVY_WATCH:-}; do
    m=$(stat -f %m "$f" 2>/dev/null || echo 0)
    [ "$m" -gt "$last" ] && last=$m
  done
  [ $((now - last)) -ge "$stall" ] && { reason=stall; break; }
done

if [ -n "$reason" ]; then
  stop_job
  echo "heavy: KILLED $name ($reason) after $(($(date +%s) - start))s, log $log" | tee -a "$log"
  [ "$reason" = timeout ] && exit 124
  exit 125
fi
wait $pid; rc=$?
sleep 1
echo "heavy: $name exit=$rc after $(($(date +%s) - start))s"
exit $rc
