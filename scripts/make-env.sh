#!/bin/sh
# Creates .env from .env.example with fresh secrets. Does nothing if .env exists.
set -eu
cd "$(dirname "$0")/.."
if [ -f .env ]; then
  echo ".env already exists, leaving it unchanged"
  exit 0
fi

rand_hex() { od -An -tx1 -N"$1" /dev/urandom | tr -d ' \n'; }

if command -v go >/dev/null 2>&1; then
  keys=$(cd api && go run ./cmd/vapidkeys)
else
  keys=$(docker run --rm -v "$PWD/api:/src" -w /src golang:1.26-alpine go run ./cmd/vapidkeys)
fi
pub=$(printf '%s\n' "$keys" | sed -n 's/^VAPID_PUBLIC_KEY=//p')
priv=$(printf '%s\n' "$keys" | sed -n 's/^VAPID_PRIVATE_KEY=//p')

sed -e "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(rand_hex 16)|" \
    -e "s|^VAPID_PUBLIC_KEY=.*|VAPID_PUBLIC_KEY=$pub|" \
    -e "s|^VAPID_PRIVATE_KEY=.*|VAPID_PRIVATE_KEY=$priv|" \
    -e "s|^TEST_ENDPOINTS_TOKEN=.*|TEST_ENDPOINTS_TOKEN=$(rand_hex 16)|" \
    .env.example > .env
chmod 600 .env
echo "Created .env with new secrets (not tracked by git)."
