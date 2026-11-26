#!/usr/bin/env bash
set -euo pipefail

AUTH_URL="${AUTH_URL:-https://auth-service-820188891789.europe-west2.run.app}"
STORE_URL="${STORE_URL:-https://be-ready-store.onrender.com}"
TEST_EMAIL="${TEST_EMAIL:-}"
TEST_PASSWORD="${TEST_PASSWORD:-}"
ORIGIN_HEADER="${ORIGIN_HEADER:-https://be-ready-store.onrender.com}"

pass() { printf '[PASS] %s\n' "$1"; }
fail() { printf '[FAIL] %s\n' "$1" >&2; exit 1; }

# 1. Auth service reachability (/api/v1/auth/me rejects missing token with 401)
AUTH_REACH_STATUS="$(curl -s -o /dev/null -w '%{http_code}' "${AUTH_URL}/api/v1/auth/me")"
[[ "$AUTH_REACH_STATUS" == "401" ]] && pass "GET /api/v1/auth/me (unauth) -> 401" || fail "GET /api/v1/auth/me (unauth) -> ${AUTH_REACH_STATUS}"

# 2. Storefront root UI
STORE_STATUS="$(curl -s -o /dev/null -w '%{http_code}' "${STORE_URL}/")"
[[ "$STORE_STATUS" == "200" ]] && pass "GET / storefront -> 200" || fail "GET / storefront -> ${STORE_STATUS}"

# 3. CORS preflight on auth-service
CORS_STATUS="$(curl -s -o /dev/null -w '%{http_code}' \
  -X OPTIONS "${AUTH_URL}/api/v1/auth/login" \
  -H "Origin: ${ORIGIN_HEADER}" \
  -H "Access-Control-Request-Method: POST" \
  -H "Access-Control-Request-Headers: Content-Type, Authorization")"
[[ "$CORS_STATUS" == "204" || "$CORS_STATUS" == "200" ]] && pass "OPTIONS /login CORS -> ${CORS_STATUS}" || fail "OPTIONS /login CORS -> ${CORS_STATUS}"

# 4. Unauthenticated /api/v1/orders must be rejected (401)
UNAUTH_ORDERS_STATUS="$(curl -s -o /dev/null -w '%{http_code}' "${STORE_URL}/api/v1/orders")"
[[ "$UNAUTH_ORDERS_STATUS" == "401" ]] && pass "GET /api/v1/orders without token -> 401" || fail "GET /api/v1/orders without token -> ${UNAUTH_ORDERS_STATUS}"

# 5. Forgot-password returns neutral 200
FORGOT_EMAIL="${TEST_EMAIL:-probe@rare-goods.uk}"
FORGOT_STATUS="$(curl -s -o /dev/null -w '%{http_code}' \
  -X POST "${AUTH_URL}/api/v1/auth/forgot-password" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"${FORGOT_EMAIL}\"}")"
[[ "$FORGOT_STATUS" == "200" ]] && pass "POST /forgot-password -> 200" || fail "POST /forgot-password -> ${FORGOT_STATUS}"

# 6. Login, /auth/me, and authenticated /api/v1/orders (when credentials are provided)
if [[ -n "$TEST_EMAIL" && -n "$TEST_PASSWORD" ]]; then
  LOGIN_RESP="$(curl -s -w '\n%{http_code}' \
    -X POST "${AUTH_URL}/api/v1/auth/login" \
    -H "Content-Type: application/json" \
    -d "{\"email\":\"${TEST_EMAIL}\",\"password\":\"${TEST_PASSWORD}\"}")"
  LOGIN_STATUS="$(printf '%s\n' "$LOGIN_RESP" | tail -n1)"
  LOGIN_BODY="$(printf '%s\n' "$LOGIN_RESP" | sed '$d')"
  [[ "$LOGIN_STATUS" == "200" ]] && pass "POST /login -> 200" || fail "POST /login -> ${LOGIN_STATUS}: ${LOGIN_BODY}"

  TOKEN="$(printf '%s' "$LOGIN_BODY" | python3 -c 'import sys, json; print(json.load(sys.stdin).get("token", ""))')"
  [[ -n "$TOKEN" ]] && pass "JWT received from /login" || fail "Missing token in /login response"

  ME_STATUS="$(curl -s -o /dev/null -w '%{http_code}' \
    -H "Authorization: Bearer ${TOKEN}" \
    "${AUTH_URL}/api/v1/auth/me")"
  [[ "$ME_STATUS" == "200" ]] && pass "GET /auth/me with Bearer token -> 200" || fail "GET /auth/me -> ${ME_STATUS}"

  ORDERS_RESP="$(curl -s -w '\n%{http_code}' \
    -H "Authorization: Bearer ${TOKEN}" \
    "${STORE_URL}/api/v1/orders?user_id=spoofed-other-user")"
  ORDERS_STATUS="$(printf '%s\n' "$ORDERS_RESP" | tail -n1)"
  ORDERS_BODY="$(printf '%s\n' "$ORDERS_RESP" | sed '$d')"
  [[ "$ORDERS_STATUS" == "200" ]] && pass "GET /api/v1/orders with Bearer token -> 200" || fail "GET /api/v1/orders -> ${ORDERS_STATUS}: ${ORDERS_BODY}"
  printf 'Orders response: %s\n' "$ORDERS_BODY"
else
  printf '[SKIP] Set TEST_EMAIL and TEST_PASSWORD to test /login, /auth/me, and /api/v1/orders\n'
fi
