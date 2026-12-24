#!/bin/bash
set -euo pipefail

APP_IMAGE="${APP_IMAGE:-quay.io/cmbsolver/quantix}"
APP_NAME="${APP_CONTAINER_NAME:-quantix-duckdb-app}"
APP_BIND_ADDRESS="${APP_BIND_ADDRESS:-0.0.0.0}"
APP_PORT="${APP_PORT:-3301}"
QUANTIX_DATA_VOLUME="${QUANTIX_DATA_VOLUME:-quantix-duckdb-data}"

if ! command -v podman >/dev/null 2>&1; then
  printf 'podman is required to deploy Quantix.\n' >&2
  exit 1
fi

if podman container exists "$APP_NAME" 2>/dev/null; then
  printf 'Container %s already exists; it was not changed. Remove or rename it manually after verifying it is safe to do so.\n' "$APP_NAME" >&2
  exit 1
fi

if [[ -n "${QUANTIX_DATA_DIR:-}" ]]; then
  if [[ "$QUANTIX_DATA_DIR" != /* ]]; then
    printf 'QUANTIX_DATA_DIR must be an absolute host path.\n' >&2
    exit 1
  fi
  mkdir -p -- "$QUANTIX_DATA_DIR"
  STORAGE_MOUNT="$QUANTIX_DATA_DIR:/data:Z"
else
  podman volume create "$QUANTIX_DATA_VOLUME" >/dev/null
  STORAGE_MOUNT="$QUANTIX_DATA_VOLUME:/data:Z"
fi

echo "Pulling the Quantix image..."
podman pull "$APP_IMAGE"

echo "Starting Quantix with persistent DuckDB storage..."
podman run -d \
  --name "$APP_NAME" \
  --restart unless-stopped \
  --publish "${APP_BIND_ADDRESS}:${APP_PORT}:3301" \
  --volume "$STORAGE_MOUNT" \
  --env QUANTIX_DB_PATH=/data/quantix.duckdb \
  "$APP_IMAGE"

printf 'Quantix is running at http://%s:%s\n' "$APP_BIND_ADDRESS" "$APP_PORT"