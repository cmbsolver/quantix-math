#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
source "$SCRIPT_DIR/common.sh"

test_root="$(mktemp -d)"
trap 'rm -rf -- "$test_root"' EXIT

IRIS_VOLUME=quantix-test-data
unset IRIS_DATA_DIR || true
iris_select_storage
[[ "$IRIS_STORAGE_MOUNT" == 'quantix-test-data:/durable' ]] || {
	printf 'named-volume default did not select the expected mount\n' >&2
	exit 1
}

IRIS_DATA_DIR="$test_root/nvme data/iris"
iris_select_storage
[[ -d "$IRIS_DATA_DIR" && "$IRIS_STORAGE_MOUNT" == "$IRIS_DATA_DIR:/durable:Z" ]] || {
	printf 'absolute directory with spaces was not prepared correctly\n' >&2
	exit 1
}

IRIS_DATA_DIR=relative/path
if iris_select_storage >/dev/null 2>&1; then
	printf 'relative IRIS_DATA_DIR was unexpectedly accepted\n' >&2
	exit 1
fi

podman() {
	case "$*" in
		'ps --format {{.Names}}|{{.Image}}|{{.Ports}}')
			printf '%s\n' \
				'iris-community|docker.io/intersystems/iris-community:latest-cd|127.0.0.1:52773->52773/tcp' \
				'quantix-iris-dev|custom/iris-test:latest|' \
				'quantix-db|docker.io/library/postgres:latest|127.0.0.1:5432->5432/tcp'
			;;
		'container exists quantix-iris-dev') return 1 ;;
		*) printf 'unexpected discovery command: %s\n' "$*" >&2; return 2 ;;
	esac
}
discovered_containers="$(iris_running_containers)"
[[ "$discovered_containers" == $'iris-community|docker.io/intersystems/iris-community:latest-cd|127.0.0.1:52773->52773/tcp\nquantix-iris-dev|custom/iris-test:latest|' ]] || {
	printf 'IRIS discovery did not filter running containers correctly\n' >&2
	exit 1
}
unset IRIS_CONTAINER || true
if iris_resolve_dev_container 0 quantix-iris-dev >/dev/null 2>&1; then
	printf 'noninteractive IRIS discovery did not require an explicit choice\n' >&2
	exit 1
fi
IRIS_CONTAINER=chosen-iris
iris_resolve_dev_container 1 quantix-iris-dev || {
	printf 'an explicit IRIS_CONTAINER override was rejected\n' >&2
	exit 1
}
[[ "$IRIS_CONTAINER" == chosen-iris ]] || {
	printf 'an explicit IRIS_CONTAINER override was not preserved\n' >&2
	exit 1
}

MOCK_MOUNT_TYPE=bind
MOCK_MOUNT_NAME=''
MOCK_MOUNT_SOURCE="$test_root/other-directory"
podman() {
	case "$4" in
		*'.Type'*) printf '%s' "$MOCK_MOUNT_TYPE" ;;
		*'.Name'*) printf '%s' "$MOCK_MOUNT_NAME" ;;
		*'.Source'*) printf '%s' "$MOCK_MOUNT_SOURCE" ;;
		*) printf 'unexpected inspect format: %s\n' "$4" >&2; return 2 ;;
	esac
}
IRIS_DATA_DIR="$test_root/nvme data/iris"
if iris_assert_storage_compatible quantix-iris-test >/dev/null 2>&1; then
	printf 'a container with a different bind mount was unexpectedly accepted\n' >&2
	exit 1
fi
MOCK_MOUNT_SOURCE="$IRIS_DATA_DIR"
iris_assert_storage_compatible quantix-iris-test || {
	printf 'a container with the selected bind mount was unexpectedly rejected\n' >&2
	exit 1
}

unset IRIS_DATA_DIR
MOCK_MOUNT_TYPE=volume
MOCK_MOUNT_NAME="$IRIS_VOLUME"
iris_assert_storage_compatible quantix-iris-test || {
	printf 'a container with the selected named volume was unexpectedly rejected\n' >&2
	exit 1
}
MOCK_MOUNT_NAME=other-volume
if iris_assert_storage_compatible quantix-iris-test >/dev/null 2>&1; then
	printf 'a container with a different named volume was unexpectedly accepted\n' >&2
	exit 1
fi

printf 'IRIS storage regression tests passed.\n'