#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
source "$SCRIPT_DIR/common.sh"

iris_defaults
if (( $# > 1 )); then
	printf 'Usage: %s [iris-container-name]\n' "$0" >&2
	exit 2
fi
IRIS_CONTAINER="${1:-${IRIS_CONTAINER:-quantix-iris-dev}}"

wait_for_iris "$IRIS_CONTAINER"
provision_iris "$IRIS_CONTAINER"