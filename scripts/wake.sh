#!/bin/sh
# Wakes a sleeping free-tier server before a demo or test: calls /healthz until
# it answers 200, for up to about three minutes.
set -u
base=${1:-http://localhost:8787}
i=1
while [ $i -le 60 ]; do
  code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 20 "$base/healthz" || true)
  if [ "$code" = "200" ]; then
    echo "awake: $base (attempt $i)"
    exit 0
  fi
  echo "waiting for $base (attempt $i, status ${code:-none})"
  i=$((i + 1))
  sleep 3
done
echo "server did not wake up" >&2
exit 1
