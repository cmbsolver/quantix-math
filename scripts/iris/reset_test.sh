#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
source "$SCRIPT_DIR/common.sh"

test_root="$(mktemp -d)"
trap 'rm -rf -- "$test_root"' EXIT
TEST_STORAGE_MOUNT="$test_root/persistent:/durable:Z"

MOCK_CALLS=()
MOCK_FAIL_POD=''
podman() {
	case "$*" in
		"ps --all --format {{.Names}}|{{.Image}}|{{.PodName}}")
			printf '%s\n' \
				'quantix-iris-dev|custom/iris:latest|--' \
				'stopped-iris|docker.io/intersystems/iris-community:latest-cd|' \
				'prod-iris-one|intersystems/iris:latest|prod-pod' \
				'prod-iris-two|intersystems/iris:latest|prod-pod' \
				'sidecar|docker.io/library/redis:latest|prod-pod' \
				'quantix-app|quay.io/cmbsolver/quantix:latest|quantix-pod' \
				'unrelated-db|docker.io/library/postgres:latest|other-pod'
			;;
		"pod ps --format {{.Name}}")
			printf '%s\n' prod-pod quantix-pod other-pod
			;;
		'volume exists '*) return 1 ;;
		'pod rm --force '*)
			MOCK_CALLS+=("$*")
			[[ -z "$MOCK_FAIL_POD" || "$*" != "pod rm --force $MOCK_FAIL_POD" ]]
			;;
		'rm --force '*) MOCK_CALLS+=("$*") ;;
		*) printf 'unexpected mocked Podman command: %s\n' "$*" >&2; return 2 ;;
	esac
}

iris_plan_dev_cleanup 1 quantix-iris-dev "$TEST_STORAGE_MOUNT" >"$test_root/preview"
[[ ${#IRIS_CLEANUP_PODS[@]} -eq 2 ]] || {
	printf 'cleanup did not deduplicate matched containers by pod\n' >&2
	exit 1
}
[[ " ${IRIS_CLEANUP_PODS[*]} " == *' prod-pod '* && " ${IRIS_CLEANUP_PODS[*]} " == *' quantix-pod '* ]] || {
	printf 'IRIS-containing and known deployment pods were not selected\n' >&2
	exit 1
}
[[ ${#IRIS_CLEANUP_CONTAINERS[@]} -eq 2 ]] || {
	printf 'standalone development and stopped IRIS containers were not selected\n' >&2
	exit 1
}
if [[ " ${IRIS_CLEANUP_PODS[*]} ${IRIS_CLEANUP_CONTAINERS[*]} " == *' other-pod '* || " ${IRIS_CLEANUP_PODS[*]} ${IRIS_CLEANUP_CONTAINERS[*]} " == *' unrelated-db '* ]]; then
	printf 'an unrelated database or pod was selected for removal\n' >&2
	exit 1
fi
preview="$(<"$test_root/preview")"
if [[ "$preview" != *'container: sidecar [also removed]'* || "$preview" != *'removing this pod also removes every container in it'* ]]; then
	printf 'cleanup preview did not warn about every pod container\n' >&2
	exit 1
fi
if [[ "$preview" != *"Persistent storage selected for reset: $TEST_STORAGE_MOUNT"* || "$preview" != *'permanently deletes /durable/iris'* ]]; then
	printf 'cleanup preview did not identify the selected data to be erased\n' >&2
	exit 1
fi

if iris_plan_dev_cleanup 0 quantix-iris-dev "$TEST_STORAGE_MOUNT" >/dev/null 2>&1; then
	printf 'cleanup without a terminal or --yes was unexpectedly accepted\n' >&2
	exit 1
fi
[[ ${#MOCK_CALLS[@]} -eq 0 ]] || {
	printf 'a refused cleanup made destructive Podman calls\n' >&2
	exit 1
}

python3 - "$SCRIPT_DIR/common.sh" <<'PY'
import os
import pty
import select
import shlex
import signal
import sys
import time

common_sh = shlex.quote(sys.argv[1])
command = f"""
set -e
source {common_sh}
podman() {{
    case "$*" in
        "ps --all --format {{{{.Names}}}}|{{{{.Image}}}}|{{{{.PodName}}}}") printf '%s\\n' 'cancel-iris|example/iris:latest|--' ;;
        "pod ps --format {{{{.Name}}}}") : ;;
        *) printf 'UNEXPECTED_DESTRUCTIVE_CALL:%s\\n' "$*" ;;
    esac
}}
iris_plan_dev_cleanup 0 cancel-iris cancel-storage:/durable
"""
pid, fd = pty.fork()
if pid == 0:
    os.execv("/bin/bash", ["bash", "-c", command])

output = bytearray()
sent_response = False
status = None
deadline = time.monotonic() + 10
while time.monotonic() < deadline:
    ready, _, _ = select.select([fd], [], [], 0.1)
    if ready:
        try:
            chunk = os.read(fd, 4096)
        except OSError:
            _, status = os.waitpid(pid, 0)
            break
        if not chunk:
            _, status = os.waitpid(pid, 0)
            break
        output.extend(chunk)
        if not sent_response and b"permanently erase the selected development IRIS data" in output:
            os.write(fd, b"n\n")
            sent_response = True

    waited, child_status = os.waitpid(pid, os.WNOHANG)
    if waited:
        status = child_status
        break

if status is None:
    try:
        os.kill(pid, signal.SIGKILL)
    except ProcessLookupError:
        pass
    os.waitpid(pid, 0)
    raise SystemExit("interactive cleanup cancellation timed out")
os.close(fd)
result = output.decode(errors="replace")
if not sent_response or os.waitstatus_to_exitcode(status) == 0:
    raise SystemExit(f"interactive cleanup cancellation was not rejected:\n{result}")
if "Cleanup cancelled; no containers, pods, or data were removed." not in result:
    raise SystemExit(f"interactive cleanup cancellation message was missing:\n{result}")
if "UNEXPECTED_DESTRUCTIVE_CALL" in result:
    raise SystemExit(f"interactive cleanup cancellation made a destructive call:\n{result}")
PY

iris_plan_dev_cleanup 1 quantix-iris-dev "$TEST_STORAGE_MOUNT" >/dev/null
iris_remove_dev_cleanup
[[ ${#MOCK_CALLS[@]} -eq 4 ]] || {
	printf 'cleanup did not remove exactly the selected pods and standalone containers\n' >&2
	exit 1
}
[[ " ${MOCK_CALLS[*]} " == *'pod rm --force prod-pod'* && " ${MOCK_CALLS[*]} " == *'pod rm --force quantix-pod'* ]] || {
	printf 'selected pods were not removed\n' >&2
	exit 1
}
[[ " ${MOCK_CALLS[*]} " != *'other-pod'* && " ${MOCK_CALLS[*]} " != *'unrelated-db'* ]] || {
	printf 'an unrelated pod or container was removed\n' >&2
	exit 1
}

MOCK_CALLS=()
MOCK_FAIL_POD=prod-pod
iris_plan_dev_cleanup 1 quantix-iris-dev "$TEST_STORAGE_MOUNT" >/dev/null
if iris_remove_dev_cleanup >/dev/null 2>&1; then
	printf 'a failed pod removal was reported as successful\n' >&2
	exit 1
fi
[[ ${#MOCK_CALLS[@]} -eq 1 ]] || {
	printf 'cleanup continued after a pod removal failure\n' >&2
	exit 1
}
MOCK_FAIL_POD=''

podman() {
	case "$*" in
		"ps --all --format {{.Names}}|{{.Image}}|{{.PodName}}"|"pod ps --format {{.Name}}") : ;;
		*) printf 'unexpected no-target cleanup command: %s\n' "$*" >&2; return 2 ;;
	esac
}
if iris_plan_dev_cleanup 0 quantix-iris-dev "$TEST_STORAGE_MOUNT" >"$test_root/no-target-preview" 2>&1; then
	printf 'cleanup without a terminal was accepted when no containers existed\n' >&2
	exit 1
fi
preview="$(<"$test_root/no-target-preview")"
if [[ "$preview" != *"Persistent storage selected for reset: $TEST_STORAGE_MOUNT"* || "$preview" != *'Refusing destructive cleanup without a terminal'* ]]; then
	printf 'no-target cleanup did not require confirmation for the data reset\n' >&2
	exit 1
fi

MOCK_STORAGE_TYPE=bind
MOCK_STORAGE_SOURCE="$test_root/existing-nvme"
MOCK_STORAGE_NAME=''
MOCK_VOLUME_EXISTS_STATUS=1
podman() {
	case "$*" in
		'volume exists '*) return "$MOCK_VOLUME_EXISTS_STATUS" ;;
		*'.Type'*) printf '%s' "$MOCK_STORAGE_TYPE" ;;
		*'.Source'*) printf '%s' "$MOCK_STORAGE_SOURCE" ;;
		*'.Name'*) printf '%s' "$MOCK_STORAGE_NAME" ;;
		*) printf 'unexpected storage inspection: %s\n' "$*" >&2; return 2 ;;
	esac
}
mkdir -p -- "$MOCK_STORAGE_SOURCE"
IRIS_VOLUME=quantix-iris-dev-data
unset IRIS_DATA_DIR
iris_reuse_dev_storage quantix-iris-dev >/dev/null
iris_select_storage
[[ "$IRIS_DATA_DIR" == "$MOCK_STORAGE_SOURCE" && "$IRIS_STORAGE_MOUNT" == "$MOCK_STORAGE_SOURCE:/durable:Z" ]] || {
	printf 'an existing development bind mount was not preserved\n' >&2
	exit 1
}

MOCK_STORAGE_TYPE=volume
MOCK_STORAGE_NAME=existing-development-volume
unset IRIS_DATA_DIR
iris_reuse_dev_storage quantix-iris-dev >/dev/null
iris_select_storage
[[ "$IRIS_VOLUME" == "$MOCK_STORAGE_NAME" && "$IRIS_STORAGE_MOUNT" == "$MOCK_STORAGE_NAME:/durable" ]] || {
	printf 'an existing development named volume was not preserved\n' >&2
	exit 1
}

MOCK_STORAGE_TYPE=tmpfs
if iris_reuse_dev_storage quantix-iris-dev >/dev/null 2>&1; then
	printf 'an unsupported existing development storage mount was accepted\n' >&2
	exit 1
fi

MOCK_EXPECTED_MOUNT="$test_root/reset-storage:/durable:Z"
MOCK_RESET_FAIL=0
IRIS_IMAGE=test/iris:reset
mkdir -p -- "$test_root/reset-storage/iris/mgr/QUANTIX" "$test_root/reset-storage/preserve"
touch "$test_root/reset-storage/iris/mgr/QUANTIX/IRIS.DAT" "$test_root/reset-storage/preserve/marker"
podman() {
	if [[ "${1:-}" == run ]]; then
		if (($# != 12)) || [[ "$2" != --rm || "$3" != --user || "$4" != 0:0 || "$5" != --volume || \
			"$6" != "$MOCK_EXPECTED_MOUNT" || "$7" != --entrypoint || "$8" != /bin/sh || \
			"$9" != "$IRIS_IMAGE" || "${10}" != -eu || "${11}" != -c || "${12}" != 'rm -rf -- /durable/iris' ]]; then
			printf 'unexpected development storage reset command: %s\n' "$*" >&2
			return 2
		fi
		((MOCK_RESET_FAIL == 0)) || return 1
		rm -rf -- "$test_root/reset-storage/iris"
		return 0
	fi
	case "$*" in
		*'.Type'*) printf '%s' "$MOCK_STORAGE_TYPE" ;;
		*'.Source'*) printf '%s' "$MOCK_STORAGE_SOURCE" ;;
		*'.Name'*) printf '%s' "$MOCK_STORAGE_NAME" ;;
		*) printf 'unexpected storage inspection: %s\n' "$*" >&2; return 2 ;;
	esac
}
IRIS_STORAGE_MOUNT="$MOCK_EXPECTED_MOUNT"
iris_reset_dev_storage
[[ ! -e "$test_root/reset-storage/iris" && -f "$test_root/reset-storage/preserve/marker" ]] || {
	printf 'development reset did not erase only the IRIS subtree\n' >&2
	exit 1
}

mkdir -p -- "$test_root/reset-storage/iris/mgr/QUANTIX"
touch "$test_root/reset-storage/iris/mgr/QUANTIX/IRIS.DAT"
MOCK_RESET_FAIL=1
if iris_reset_dev_storage >/dev/null 2>&1; then
	printf 'a failed storage reset was reported as successful\n' >&2
	exit 1
fi
[[ -f "$test_root/reset-storage/iris/mgr/QUANTIX/IRIS.DAT" ]] || {
	printf 'storage reset failure did not preserve the existing data\n' >&2
	exit 1
}

printf 'IRIS development reset regression tests passed.\n'