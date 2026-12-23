#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=scripts/iris/common.sh
source "$SCRIPT_DIR/scripts/iris/common.sh"

iris_defaults

# Define names
POD_NAME="quantix-pod"
APP_NAME="quantix-app"
IRIS_CONTAINER="quantix-iris"
IRIS_VOLUME="quantix-iris-data"
APP_IMAGE="${APP_IMAGE:-quay.io/cmbsolver/quantix}"
IRIS_BIND_ADDRESS="${IRIS_BIND_ADDRESS:-0.0.0.0}"

if ! command -v podman >/dev/null 2>&1; then
  printf 'podman is required to deploy Quantix.\n' >&2
  exit 1
fi

iris_select_storage

echo "Pulling latest images..."
podman pull "$APP_IMAGE"
podman pull "$IRIS_IMAGE"
if [[ -z "${IRIS_DATA_DIR:-}" ]]; then
  podman volume create "$IRIS_VOLUME" >/dev/null
fi

if podman pod exists "$POD_NAME"; then
  echo "Removing existing pod (the named IRIS data volume is preserved)..."
  podman pod rm -f "$POD_NAME"
fi

echo "Creating the pod..."
podman pod create --name "$POD_NAME" -p "${IRIS_BIND_ADDRESS}:3301:3301"

echo "Starting IRIS in the pod..."
podman run -d \
  --name "$IRIS_CONTAINER" \
  --pod "$POD_NAME" \
  --volume "$IRIS_STORAGE_MOUNT" \
  --env ISC_DATA_DIRECTORY=/durable/iris \
  "$IRIS_IMAGE"

wait_for_iris "$IRIS_CONTAINER"
provision_iris "$IRIS_CONTAINER"

echo "Starting the Quantix application container in the pod..."
podman run -d \
  --name "$APP_NAME" \
  --pod "$POD_NAME" \
  --env QUANTIX_IRIS_HOST=127.0.0.1 \
  --env QUANTIX_IRIS_PORT=1972 \
  --env "QUANTIX_IRIS_NAMESPACE=$QUANTIX_IRIS_NAMESPACE" \
  --env "QUANTIX_IRIS_USERNAME=$QUANTIX_IRIS_USERNAME" \
  --env QUANTIX_IRIS_PASSWORD \
  "$APP_IMAGE"

echo "Deployment complete."
podman pod ps
podman ps --filter "pod=$POD_NAME"