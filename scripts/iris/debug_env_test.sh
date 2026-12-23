#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
source "$SCRIPT_DIR/common.sh"

test_root="$(mktemp -d)"
trap 'rm -rf -- "$test_root"' EXIT
debug_env="$test_root/dev.settings.env"
password='Dev!@#%+=-9'

iris_write_debug_env "$debug_env" 0.0.0.0 19732 QUANTIX quantix_dev "$password"
expected=$'QUANTIX_IRIS_HOST="127.0.0.1"\nQUANTIX_IRIS_PORT="19732"\nQUANTIX_IRIS_NAMESPACE="QUANTIX"\nQUANTIX_IRIS_USERNAME="quantix_dev"\nQUANTIX_IRIS_PASSWORD="Dev!@#%+=-9"'
content="$(<"$debug_env")"
[[ "$content" == "$expected" ]] || {
	printf 'debug environment file did not contain the expected quoted settings\n' >&2
	exit 1
}
[[ "$(stat -c '%a' "$debug_env")" == 600 ]] || {
	printf 'debug environment file permissions were not 0600\n' >&2
	exit 1
}
[[ "$content" != *IRIS_SYS_PASSWORD* ]] || {
	printf 'debug environment file included the administrator password setting\n' >&2
	exit 1
}
(
	source "$debug_env"
	[[ "$QUANTIX_IRIS_HOST" == 127.0.0.1 && "$QUANTIX_IRIS_PORT" == 19732 && \
		"$QUANTIX_IRIS_NAMESPACE" == QUANTIX && "$QUANTIX_IRIS_USERNAME" == quantix_dev && \
		"$QUANTIX_IRIS_PASSWORD" == "$password" ]]
)

iris_write_debug_env "$debug_env" 192.0.2.15 44231 DEV_NS another_user 'Update#+=9'
expected=$'QUANTIX_IRIS_HOST="192.0.2.15"\nQUANTIX_IRIS_PORT="44231"\nQUANTIX_IRIS_NAMESPACE="DEV_NS"\nQUANTIX_IRIS_USERNAME="another_user"\nQUANTIX_IRIS_PASSWORD="Update#+=9"'
[[ "$(<"$debug_env")" == "$expected" ]] || {
	printf 'debug environment file was not refreshed with the new connection settings\n' >&2
	exit 1
}
[[ "$(stat -c '%a' "$debug_env")" == 600 ]] || {
	printf 'refreshed debug environment file permissions were not 0600\n' >&2
	exit 1
}

previous_content="$(<"$debug_env")"
if iris_write_debug_env "$debug_env" 'bad host' 19732 QUANTIX quantix_dev "$password" >/dev/null 2>&1; then
	printf 'invalid bind address was accepted\n' >&2
	exit 1
fi
[[ "$(<"$debug_env")" == "$previous_content" ]] || {
	printf 'invalid bind address changed the existing debug environment file\n' >&2
	exit 1
}
if iris_write_debug_env "$test_root/missing/dev.settings.env" 127.0.0.1 19732 QUANTIX quantix_dev "$password" >/dev/null 2>&1; then
	printf 'debug environment writer succeeded when its output directory was missing\n' >&2
	exit 1
fi

printf 'IRIS debug environment regression tests passed.\n'