#!/bin/sh

set -eu

BASE_URL="${BASE_URL:-http://localhost:8080}"
TEST_USER="${TEST_USER:-goboard_smoke_$(date +%s)_$$}"
TEST_PASSWORD="${TEST_PASSWORD:-goboard-smoke-password}"
TEST_MESSAGE="${TEST_MESSAGE:-smoke test message}"
ADMIN_TOKEN="${ADMIN_TOKEN:-}"

tmp_dir="$(mktemp -d)"
cookie_jar="$tmp_dir/cookies.txt"
backend_json="$tmp_dir/backend.json"

remove_temp_files() {
	rm -f "$cookie_jar" "$backend_json"
	rmdir "$tmp_dir"
}

request() {
	curl --fail-with-body --silent --show-error "$@"
}

cleanup() {
	if [ -n "$ADMIN_TOKEN" ]; then
		request \
			-X DELETE \
			-H "Token-Id: $ADMIN_TOKEN" \
			"$BASE_URL/admin/user/$TEST_USER" >/dev/null
	fi
}

trap 'cleanup; remove_temp_files' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

printf 'Registering %s...\n' "$TEST_USER"
request \
	-c "$cookie_jar" \
	--data-urlencode "login=$TEST_USER" \
	--data-urlencode "password=$TEST_PASSWORD" \
	"$BASE_URL/user/add" >/dev/null

printf 'Authenticating %s...\n' "$TEST_USER"
request \
	-c "$cookie_jar" \
	--data-urlencode "login=$TEST_USER" \
	--data-urlencode "password=$TEST_PASSWORD" \
	"$BASE_URL/user/login" >/dev/null

printf 'Posting a message...\n'
request \
	-b "$cookie_jar" \
	--data-urlencode "message=$TEST_MESSAGE" \
	"$BASE_URL/post" >/dev/null

printf 'Reading the JSON backend...\n'
request "$BASE_URL/backend/json?last=0" >"$backend_json"

if ! grep -Fq "\"login\":\"$TEST_USER\"" "$backend_json"; then
	echo "Smoke test failed: posted login was not found in the backend" >&2
	exit 1
fi

if ! grep -Fq "\"message\":\"$TEST_MESSAGE\"" "$backend_json"; then
	echo "Smoke test failed: posted message was not found in the backend" >&2
	exit 1
fi

printf 'Reading TSV and XML backends...\n'
request "$BASE_URL/backend/tsv" >/dev/null
request "$BASE_URL/backend/xml" >/dev/null

echo "API smoke test passed"
