#!/usr/bin/env bash
# Smoke test: build and run the service against a PostgreSQL container,
# exercise the core API flow, then clean up all processes and temp data.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

PORT="${PORT:-8080}"
BASE_URL="http://127.0.0.1:${PORT}"
SERVER_PID=""
COMPOSE_ID=""
TMP_DIR="$(mktemp -d)"
DB_CONTAINER="semver-smoke-db-$$"

cleanup() {
  set +e
  if [[ -n "$SERVER_PID" ]]; then
    kill "$SERVER_PID" 2>/dev/null
    wait "$SERVER_PID" 2>/dev/null
  fi
  if [[ -n "$COMPOSE_ID" ]]; then
    docker rm -f "$COMPOSE_ID" >/dev/null 2>&1
  fi
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

log() { printf '[smoke] %s\n' "$1"; }

fail() { log "FAIL: $1"; exit 1; }

# 1. Start a throwaway PostgreSQL container.
log "starting postgres container"
COMPOSE_ID="$DB_CONTAINER"
docker run -d --name "$DB_CONTAINER" \
  -e POSTGRES_USER=postgres \
  -e POSTGRES_PASSWORD=postgres \
  -e POSTGRES_DB=semver \
  -p 15432:5432 \
  postgres:16-alpine >/dev/null

# Wait for DB readiness.
for _ in $(seq 1 30); do
  if docker exec "$DB_CONTAINER" pg_isready -U postgres -d semver >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

export DATABASE_URL="postgres://postgres:postgres@127.0.0.1:15432/semver?sslmode=disable"

# 2. Build and start the service.
log "building server"
go build -o "$TMP_DIR/server" ./cmd/server

log "starting server on port $PORT"
ADDR=":${PORT}" "$TMP_DIR/server" &
SERVER_PID=$!

# 3. Wait for health check.
for _ in $(seq 1 30); do
  if curl -fsS "$BASE_URL/healthz" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

log "checking health"
HEALTH="$(curl -fsS "$BASE_URL/healthz")"
echo "$HEALTH" | grep -q '"ok"' || fail "healthz did not report ok: $HEALTH"

log "creating component a"
curl -fsS -X POST "$BASE_URL/v1/components" \
  -H 'Content-Type: application/json' \
  -d '{"name":"a","owner":"smoke","description":"smoke test"}' | grep -q '"name":"a"' \
  || fail "failed to create component a"

log "creating component b"
curl -fsS -X POST "$BASE_URL/v1/components" \
  -H 'Content-Type: application/json' \
  -d '{"name":"b","owner":"smoke","description":"smoke test"}' | grep -q '"name":"b"' \
  || fail "failed to create component b"

log "publishing b 1.5.0"
curl -fsS -X POST "$BASE_URL/v1/components/b/versions" \
  -H 'Content-Type: application/json' \
  -d '{"version":"1.5.0","published_by":"smoke"}' | grep -q '"version":"1.5.0"' \
  || fail "failed to publish b 1.5.0"

log "publishing a 1.0.0 with dependency on b"
curl -fsS -X POST "$BASE_URL/v1/components/a/versions" \
  -H 'Content-Type: application/json' \
  -d '{"version":"1.0.0","published_by":"smoke","dependencies":[{"component":"b","constraint":">=1.0.0 <2.0.0"}]}' \
  | grep -q '"version":"1.0.0"' \
  || fail "failed to publish a 1.0.0"

log "resolving a"
RESOLVE="$(curl -fsS -X POST "$BASE_URL/v1/resolve" \
  -H 'Content-Type: application/json' \
  -d '{"requirements":[{"component":"a","constraint":">=1.0.0"}]}')"
echo "$RESOLVE" | grep -q '"component":"b"' || fail "resolution missing b: $RESOLVE"
echo "$RESOLVE" | grep -q '"version":"1.5.0"' || fail "resolution missing b 1.5.0: $RESOLVE"

log "creating a resolution snapshot"
SNAP="$(curl -fsS -X POST "$BASE_URL/v1/resolve/snapshots" \
  -H 'Content-Type: application/json' \
  -d '{"actor":"smoke","requirements":[{"component":"a","constraint":">=1.0.0"}]}')"
echo "$SNAP" | grep -q '"id"' || fail "snapshot missing id: $SNAP"
SNAP_ID="$(echo "$SNAP" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')"

log "fetching lockfile for snapshot $SNAP_ID"
curl -fsS "$BASE_URL/v1/snapshots/$SNAP_ID/lockfile" | grep -q '"resolved"' \
  || fail "lockfile missing resolved"

log "querying changelogs"
curl -fsS "$BASE_URL/v1/changelogs?limit=50" | grep -q '"items"' \
  || fail "changelogs missing items"

log "querying dependents of b"
curl -fsS "$BASE_URL/v1/components/b/dependents" | grep -q '"component"' \
  || fail "dependents missing component"

log "deprecating b 1.5.0"
curl -fsS -X POST "$BASE_URL/v1/components/b/versions/1.5.0/deprecate" \
  -H 'Content-Type: application/json' \
  -d '{"actor":"smoke","reason":"test"}' | grep -q '"status":"deprecated"' \
  || fail "failed to deprecate b 1.5.0"

log "yanking b 1.5.0"
curl -fsS -X POST "$BASE_URL/v1/components/b/versions/1.5.0/yank" \
  -H 'Content-Type: application/json' \
  -d '{"actor":"smoke","reason":"test"}' | grep -q '"status":"yanked"' \
  || fail "failed to yank b 1.5.0"

log "unyanking b 1.5.0"
curl -fsS -X POST "$BASE_URL/v1/components/b/versions/1.5.0/unyank" \
  -H 'Content-Type: application/json' \
  -d '{"actor":"smoke","reason":"mistake"}' | grep -q '"status":"deprecated"' \
  || fail "failed to unyank b 1.5.0"

log "all smoke checks passed"
