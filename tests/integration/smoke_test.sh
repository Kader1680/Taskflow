#!/usr/bin/env bash
# End-to-end smoke test against a running `docker compose up` stack.
# Exercises: register -> login -> submit job -> poll until it completes.
#
# Usage:
#   docker compose up -d --build
#   ./tests/integration/smoke_test.sh
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
EMAIL="smoke-test-$(date +%s)@example.com"
PASSWORD="smoke-test-password-123"

fail() {
  echo "FAIL: $1" >&2
  exit 1
}

echo "==> Waiting for API readiness at $BASE_URL/readyz"
for i in $(seq 1 30); do
  if curl -fsS "$BASE_URL/readyz" >/dev/null 2>&1; then
    break
  fi
  if [ "$i" -eq 30 ]; then
    fail "API did not become ready in time"
  fi
  sleep 2
done

echo "==> Registering $EMAIL"
REGISTER_RESP=$(curl -fsS -X POST "$BASE_URL/api/v1/auth/register" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}")

TOKEN=$(echo "$REGISTER_RESP" | grep -o '"token":"[^"]*"' | cut -d'"' -f4)
[ -n "$TOKEN" ] || fail "no token in register response: $REGISTER_RESP"

echo "==> Submitting a report_generate job"
CREATE_RESP=$(curl -fsS -X POST "$BASE_URL/api/v1/jobs" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"type":"report_generate","payload":{"title":"Smoke Test","rows":[{"label":"a","value":1}]}}')

JOB_ID=$(echo "$CREATE_RESP" | grep -o '"id":"[^"]*"' | head -1 | cut -d'"' -f4)
[ -n "$JOB_ID" ] || fail "no job id in create response: $CREATE_RESP"
echo "    job id: $JOB_ID"

echo "==> Polling job until it completes (max 30s)"
for i in $(seq 1 15); do
  JOB_RESP=$(curl -fsS "$BASE_URL/api/v1/jobs/$JOB_ID" -H "Authorization: Bearer $TOKEN")
  STATUS=$(echo "$JOB_RESP" | grep -o '"status":"[^"]*"' | head -1 | cut -d'"' -f4)
  echo "    attempt $i: status=$STATUS"
  if [ "$STATUS" = "completed" ]; then
    echo "==> PASS: job completed successfully"
    exit 0
  fi
  if [ "$STATUS" = "dead_letter" ]; then
    fail "job was dead-lettered: $JOB_RESP"
  fi
  sleep 2
done

fail "job did not complete within the time budget"
