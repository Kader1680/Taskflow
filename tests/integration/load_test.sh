#!/usr/bin/env bash
# A minimal, dependency-free load generator: registers one user, then
# fires N concurrent job submissions at the API. For heavier load testing
# later (the traffic-spike incident), reach for a real tool like k6, hey,
# or vegeta -- this script exists so you have something runnable on day
# one with nothing but curl and bash.
#
# Usage: ./tests/integration/load_test.sh [num_requests] [concurrency]
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
NUM_REQUESTS="${1:-100}"
CONCURRENCY="${2:-10}"
EMAIL="load-test-$(date +%s)@example.com"
PASSWORD="load-test-password-123"

echo "==> Registering load-test user"
TOKEN=$(curl -fsS -X POST "$BASE_URL/api/v1/auth/register" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}" \
  | grep -o '"token":"[^"]*"' | cut -d'"' -f4)

[ -n "$TOKEN" ] || { echo "failed to obtain token" >&2; exit 1; }

echo "==> Firing $NUM_REQUESTS requests at concurrency $CONCURRENCY"

submit_one() {
  curl -s -o /dev/null -w "%{http_code} %{time_total}\n" \
    -X POST "$BASE_URL/api/v1/jobs" \
    -H "Content-Type: application/json" \
    -H "Authorization: Bearer $TOKEN" \
    -d '{"type":"report_generate","payload":{"title":"load","rows":[{"label":"a","value":1}]}}'
}
export -f submit_one
export BASE_URL TOKEN

RESULTS_FILE=$(mktemp)
seq 1 "$NUM_REQUESTS" | xargs -P "$CONCURRENCY" -I{} bash -c submit_one > "$RESULTS_FILE"

TOTAL=$(wc -l < "$RESULTS_FILE")
SUCCESS=$(awk '$1 == 201 {c++} END {print c+0}' "$RESULTS_FILE")
AVG_MS=$(awk '{sum+=$2; n++} END {printf "%.1f", (sum/n)*1000}' "$RESULTS_FILE")

echo "==> Total: $TOTAL  Success (201): $SUCCESS  Avg latency: ${AVG_MS}ms"
rm -f "$RESULTS_FILE"
