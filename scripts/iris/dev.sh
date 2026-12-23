#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
source "$SCRIPT_DIR/common.sh"

cleanup_yes=0
while (($# > 0)); do
	case "$1" in
		--yes) cleanup_yes=1 ;;
		*)
			printf 'Usage: %s [--yes]\n' "${0##*/}" >&2
			exit 2
			;;
	esac
	shift
done

storage_override=0
if [[ -n "${IRIS_DATA_DIR:-}" || -n "${IRIS_VOLUME:-}" ]]; then
	storage_override=1
fi

iris_defaults
: "${IRIS_CONTAINER:=quantix-iris-dev}"
: "${IRIS_VOLUME:=quantix-iris-dev-data}"
: "${IRIS_BIND_ADDRESS:=127.0.0.1}"
: "${IRIS_WEB_PORT:=52773}"
debug_host="$(iris_local_debug_host "$IRIS_BIND_ADDRESS")"

if ! command -v podman >/dev/null 2>&1; then
	printf 'podman is required to start the IRIS development container.\n' >&2
	exit 1
fi
if [[ ! "$IRIS_WEB_PORT" =~ ^[0-9]+$ ]] || ((IRIS_WEB_PORT < 1 || IRIS_WEB_PORT > 65535)); then
	printf 'Invalid IRIS_WEB_PORT: expected a port from 1 to 65535\n' >&2
	exit 1
fi

if ((storage_override == 0)) && podman container exists "$IRIS_CONTAINER"; then
	iris_reuse_dev_storage "$IRIS_CONTAINER"
fi
if [[ ! "$IRIS_VOLUME" =~ ^[A-Za-z0-9][A-Za-z0-9_.-]*$ ]]; then
	printf 'Invalid IRIS_VOLUME: use letters, digits, dot, underscore, or hyphen.\n' >&2
	exit 1
fi

iris_select_storage
podman pull "$IRIS_IMAGE"
if [[ -z "${IRIS_DATA_DIR:-}" ]]; then
	podman volume create "$IRIS_VOLUME" >/dev/null
fi
iris_plan_dev_cleanup "$cleanup_yes" "$IRIS_CONTAINER" "$IRIS_STORAGE_MOUNT"
iris_remove_dev_cleanup
iris_reset_dev_storage

podman run -d \
	--name "$IRIS_CONTAINER" \
	--publish "${IRIS_BIND_ADDRESS}:${QUANTIX_IRIS_PORT}:1972" \
	--publish "${IRIS_BIND_ADDRESS}:${IRIS_WEB_PORT}:52773" \
	--volume "$IRIS_STORAGE_MOUNT" \
	--env ISC_DATA_DIRECTORY=/durable/iris \
	"$IRIS_IMAGE"

wait_for_iris "$IRIS_CONTAINER"
provision_iris "$IRIS_CONTAINER" DEVELOPMENT
debug_env_file="$SCRIPT_DIR/../../dev.settings.env"
if ! iris_write_debug_env "$debug_env_file" "$debug_host" "$QUANTIX_IRIS_PORT" \
	"$QUANTIX_IRIS_NAMESPACE" "$QUANTIX_IRIS_USERNAME" "$QUANTIX_IRIS_PASSWORD"; then
	printf 'IRIS is provisioned, but the GoLand debug environment file could not be written.\n' >&2
	exit 1
fi
printf 'GoLand debug environment file written to %s\n' "$debug_env_file"
printf 'Development IRIS is available at %s:%s, namespace %s, user %s.\n' \
	"$QUANTIX_IRIS_HOST" "$QUANTIX_IRIS_PORT" "$QUANTIX_IRIS_NAMESPACE" "$QUANTIX_IRIS_USERNAME"
printf 'Actual published port mappings:\n'
port_mappings="$(podman port "$IRIS_CONTAINER")"
if [[ -n "$port_mappings" ]]; then
	printf '%s\n' "$port_mappings"
else
	printf 'none\n'
fi