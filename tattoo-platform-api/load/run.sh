#!/usr/bin/env bash
# The load test: a database of its own with three large studios, the API with production's limits, and k6
# (load.js) for a minute. Fails when a request fails or is slower than the spec allows.
#
#   TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable load/run.sh
#
# Only ever against this machine. It drops and makes the database tattoo_load there, and nothing else.
set -euo pipefail
cd "$(dirname "$0")/.."

: "${TEST_DATABASE_URL:?a superuser connection to a Postgres on this machine}"
if [[ ! $TEST_DATABASE_URL =~ ^postgres(ql)?://([^@/?]*@)?(localhost|127\.0\.0\.1)(:[0-9]+)?/[^?]*(\?sslmode=disable)?$ ]]; then
  echo "load/run.sh: TEST_DATABASE_URL is not a Postgres on this machine" >&2
  exit 1
fi
command -v k6 >/dev/null || { echo "load/run.sh: k6 is not installed" >&2; exit 1; }

at=${TEST_DATABASE_URL#*://}; at=${at#*@}; at=${at%%/*}
out=${LOAD_OUT:-$(mktemp -d)}; mkdir -p "$out"
port=${LOAD_PORT:-18090}
slug=load-one

echo "== database"
psql "$TEST_DATABASE_URL" -qv ON_ERROR_STOP=1 -f db/bootstrap/roles.sql
psql "$TEST_DATABASE_URL" -qv ON_ERROR_STOP=1 -c 'DROP DATABASE IF EXISTS tattoo_load WITH (FORCE)' \
  -c 'CREATE DATABASE tattoo_load OWNER app_owner'
owner="postgres://app_owner:app_owner@$at/tattoo_load?sslmode=disable"
# The settings of apps/tattoo/api/values-production.yaml in the infra repo that bear on speed. ENV=dev is for the
# sign-in link, read from the dev outbox; the limits per caller hold all the same.
export ENV=dev DATABASE_URL="postgres://app_runtime:app_runtime@$at/tattoo_load?sslmode=disable" \
  MIGRATE_DATABASE_URL="$owner" DB_MAX_CONNS=20 GOMEMLIMIT=410MiB TRUSTED_PROXIES=127.0.0.1/32 \
  HTTP_ADDR=127.0.0.1:$port PUBLIC_BASE_URL=http://localhost:$port BLOB_DIR="$out/blobs"
go build -o "$out/" ./cmd/server ./cmd/migrate ./cmd/create-studio
"$out/migrate" >"$out/setup.log" 2>&1 || { cat "$out/setup.log" >&2; exit 1; }
for s in load-one load-two load-three; do
  "$out/create-studio" -slug "$s" -name "$s" -owner "$s@example.com" >>"$out/setup.log" 2>&1
  psql "$owner" -qv slug="$s" -f load/studio.sql
done
psql "$TEST_DATABASE_URL" -qc '\c tattoo_load' -c 'VACUUM ANALYZE'

echo "== server"
"$out/server" >"$out/server.log" 2>&1 &
server=$!
trap 'kill $server 2>/dev/null || true' EXIT
for _ in $(seq 60); do curl -sf -o /dev/null "http://127.0.0.1:$port/healthz" && break; sleep 0.5; done

echo "== k6 (load: $(uptime | sed 's/.*average[s]*: //'))"
status=0
k6 run --quiet -e BASE="http://127.0.0.1:$port" -e SLUG=$slug -e OUT="$out/summary.json" load/load.js || status=$?
echo "server memory: $(($(ps -o rss= -p $server) / 1024)) MiB; files in $out"
if grep -E '"?level"?[=:]"?ERROR|panic:' "$out/server.log" | head -5 | grep .; then
  echo "load/run.sh: the server logged errors" >&2
  status=1
fi
exit $status
