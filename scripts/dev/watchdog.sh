#!/bin/bash
# Reports hung or leftover work. It never kills anything; heavy.sh does that for its own job.
# usage: watchdog.sh check   one pass, silent when healthy
#        watchdog.sh wait    repeat until there is a problem, print it and exit
#        watchdog.sh notify  check plus a macOS notification, only when the problem is new (cron)
# Running subagents are listed one transcript path per line in $S/agents.txt.
set -u
PATH=$PATH:/usr/sbin # lsof, missing from cron's PATH
S=${HEAVY_DIR:-$HOME/.hermes/cache/scratch/loop}
AGENT_STALE_S=${AGENT_STALE_S:-1200}
mkdir -p "$S"

check() {
  local now name start timeout pid m t free
  now=$(date +%s)
  if [ -d "$S/heavy.lock" ]; then
    pid=$(cat "$S/heavy.lock/pid" 2>/dev/null)
    read -r name start timeout _ 2>/dev/null < "$S/heavy.lock/info"
    if [ -n "$pid" ] && ! kill -0 "$pid" 2>/dev/null; then
      echo "heavy job '${name:-?}' died and left its lock"
    elif [ -n "${start:-}" ] && [ $((now - start)) -gt $((timeout + 120)) ]; then
      echo "heavy job '$name' is past its time limit ($(((now - start) / 60)) min)"
    fi
  else
    lsof -tiTCP:3100 -sTCP:LISTEN >/dev/null 2>&1 && echo "port 3100 is busy with no heavy job running"
    lsof -tiTCP:18080 -sTCP:LISTEN >/dev/null 2>&1 && echo "port 18080 is busy with no heavy job running"
    pgrep -f 'ms-playwright/chromium' >/dev/null && echo "Playwright browser left running with no heavy job"
  fi
  if [ -f "$S/agents.txt" ]; then
    while IFS= read -r t; do
      [ -n "$t" ] || continue
      m=$(stat -f %m "$t" 2>/dev/null) || { echo "subagent transcript missing: $t"; continue; }
      [ $((now - m)) -gt "$AGENT_STALE_S" ] && echo "subagent silent for $(((now - m) / 60)) min: $t"
    done < "$S/agents.txt"
  fi
  free=$(df -m "$HOME" | awk 'NR==2{print $4}')
  [ "$free" -lt "${HEAVY_MIN_FREE_MB:-1500}" ] && echo "disk almost full: ${free} MB free"
  return 0
}

case ${1:-check} in
  check) check ;;
  wait)
    while :; do
      out=$(check)
      [ -n "$out" ] && { printf 'WATCHDOG:\n%s\n' "$out"; exit 0; }
      sleep "${WATCH_TICK_S:-60}"
    done ;;
  notify)
    out=$(check)
    key=$(printf '%s' "$out" | tr -d '0-9')
    if [ -n "$out" ] && [ "$key" != "$(cat "$S/watchdog.last" 2>/dev/null)" ]; then
      printf 'small-roastery watchdog:\n%s\n' "$out"
      osascript -e "display notification \"$(printf '%s' "$out" | head -1 | tr -d '\"\\')\" with title \"small-roastery watchdog\"" >/dev/null 2>&1
    fi
    printf '%s' "$key" > "$S/watchdog.last" ;;
  *) echo "usage: watchdog.sh check|wait|notify" >&2; exit 64 ;;
esac
