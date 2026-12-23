#!/usr/bin/env bash

iris_defaults() {
	: "${IRIS_IMAGE:=docker.io/intersystems/iris-community:latest-cd}"
	: "${QUANTIX_IRIS_HOST:=127.0.0.1}"
	: "${QUANTIX_IRIS_PORT:=1972}"
	: "${QUANTIX_IRIS_NAMESPACE:=QUANTIX}"
	: "${QUANTIX_IRIS_DATABASE:=$QUANTIX_IRIS_NAMESPACE}"
	: "${QUANTIX_IRIS_ROLE:=${QUANTIX_IRIS_DATABASE}_APP_ROLE}"
	: "${IRIS_READY_TIMEOUT:=180}"
	if [[ -z "${QUANTIX_IRIS_USERNAME:-}" ]]; then
		if [[ ! -t 0 ]]; then
			printf 'Set QUANTIX_IRIS_USERNAME when running without an interactive terminal.\n' >&2
			return 1
		fi
		local username_input
		IFS= read -r -p 'Quantix application username [quantix_app]: ' username_input || return 1
		QUANTIX_IRIS_USERNAME="${username_input:-quantix_app}"
	fi
	validate_iris_name "$QUANTIX_IRIS_NAMESPACE" "namespace" || return 1
	validate_iris_name "$QUANTIX_IRIS_DATABASE" "database" || return 1
	validate_iris_name "$QUANTIX_IRIS_USERNAME" "username" || return 1
	case "${QUANTIX_IRIS_USERNAME,,}" in
		admin|superuser|cspsystem)
			printf 'IRIS application username %s is reserved for an administrator account.\n' "$QUANTIX_IRIS_USERNAME" >&2
			return 1
			;;
	esac
	validate_iris_name "$QUANTIX_IRIS_ROLE" "role" || return 1
	if [[ ! "$QUANTIX_IRIS_PORT" =~ ^[0-9]+$ ]] || ((QUANTIX_IRIS_PORT < 1 || QUANTIX_IRIS_PORT > 65535)); then
		printf 'Invalid QUANTIX_IRIS_PORT: expected a port from 1 to 65535\n' >&2
		return 1
	fi
	if [[ ! "$IRIS_READY_TIMEOUT" =~ ^[0-9]+$ ]] || ((IRIS_READY_TIMEOUT < 1 || IRIS_READY_TIMEOUT > 3600)); then
		printf 'Invalid IRIS_READY_TIMEOUT: expected a value from 1 to 3600 seconds\n' >&2
		return 1
	fi
	iris_prompt_password IRIS_SYS_PASSWORD "${IRIS_SYS_PASSWORD:-}" "IRIS _SYSTEM" || return 1
	iris_prompt_password QUANTIX_IRIS_PASSWORD "${QUANTIX_IRIS_PASSWORD:-}" "Quantix application" || return 1
	export QUANTIX_IRIS_USERNAME QUANTIX_IRIS_PASSWORD
}

iris_prompt_password() {
	local variable="$1"
	local value="$2"
	local label="$3"
	local confirmation
	if [[ -z "$value" ]]; then
		if [[ ! -t 0 ]]; then
			printf 'Set %s when running without an interactive terminal.\n' "$variable" >&2
			return 1
		fi
		IFS= read -r -s -p "New ${label} password: " value || return 1
		printf '\n' >&2
		if ! validate_iris_password "$variable" "$value"; then
			return 1
		fi
		IFS= read -r -s -p "Confirm ${label} password: " confirmation || return 1
		printf '\n' >&2
		if [[ "$value" != "$confirmation" ]]; then
			printf '%s passwords did not match.\n' "$label" >&2
			return 1
		fi
		printf -v "$variable" '%s' "$value"
	else
		printf -v "$variable" '%s' "$value"
	fi
	validate_iris_password "$variable" "$value"
}

validate_iris_password() {
	local variable="$1"
	local value="$2"
	if (( ${#value} < 8 || ${#value} > 32 )) || [[ ! "$value" =~ ^[A-Za-z0-9_.!@#%+=-]+$ ]]; then
		printf '%s must be 8-32 characters using only letters, digits, _, ., !, @, #, %%, +, =, or -\n' "$variable" >&2
		return 1
	fi
}

validate_iris_name() {
	local value="$1"
	local label="$2"
	if [[ ! "$value" =~ ^[A-Za-z][A-Za-z0-9_]*$ ]]; then
		printf 'Invalid IRIS %s: use a letter followed by letters, digits, or underscores\n' "$label" >&2
		return 1
	fi
}

iris_local_debug_host() {
	local bind_address="$1"
	case "$bind_address" in
		0.0.0.0|'::'|'[::]')
			printf '127.0.0.1\n'
			return 0
			;;
		\[*\])
			bind_address="${bind_address:1:${#bind_address}-2}"
			if [[ ! "$bind_address" =~ ^[0-9A-Fa-f:]+$ ]]; then
				printf 'Invalid IRIS bind address for local debugging.\n' >&2
				return 1
			fi
			;;
		*)
			if [[ ! "$bind_address" =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ && ! "$bind_address" =~ ^[0-9A-Fa-f:]+$ ]]; then
				printf 'Invalid IRIS bind address for local debugging.\n' >&2
				return 1
			fi
			;;
	esac
	if [[ -z "$bind_address" ]]; then
		printf 'Invalid IRIS bind address for local debugging.\n' >&2
		return 1
	fi
	printf '%s\n' "$bind_address"
}

iris_write_debug_env() {
	local output="$1"
	local host port namespace username password temp_file
	host="$(iris_local_debug_host "$2")" || return 1
	port="$3"
	namespace="$4"
	username="$5"
	password="$6"
	if [[ ! "$port" =~ ^[0-9]+$ ]] || ((port < 1 || port > 65535)); then
		printf 'Invalid debug IRIS port: expected a port from 1 to 65535.\n' >&2
		return 1
	fi
	validate_iris_name "$namespace" "namespace" || return 1
	validate_iris_name "$username" "username" || return 1
	validate_iris_password QUANTIX_IRIS_PASSWORD "$password" || return 1
	if [[ ! -d "$(dirname -- "$output")" ]]; then
		printf 'Debug environment file directory does not exist: %s\n' "$(dirname -- "$output")" >&2
		return 1
	fi
	if ! temp_file="$(mktemp -- "$output.tmp.XXXXXX")"; then
		printf 'Could not create a temporary debug environment file.\n' >&2
		return 1
	fi
	if ! (
		umask 077
		printf 'QUANTIX_IRIS_HOST="%s"\n' "$host"
		printf 'QUANTIX_IRIS_PORT="%s"\n' "$port"
		printf 'QUANTIX_IRIS_NAMESPACE="%s"\n' "$namespace"
		printf 'QUANTIX_IRIS_USERNAME="%s"\n' "$username"
		printf 'QUANTIX_IRIS_PASSWORD="%s"\n' "$password"
	) >"$temp_file" || ! chmod 600 -- "$temp_file" || ! mv -f -- "$temp_file" "$output"; then
		rm -f -- "$temp_file"
		printf 'Could not securely write the debug environment file.\n' >&2
		return 1
	fi
}

iris_running_containers() {
	local rows name image ports name_lower image_lower
	if ! rows="$(podman ps --format '{{.Names}}|{{.Image}}|{{.Ports}}')"; then
		printf 'Could not list running Podman containers.\n' >&2
		return 1
	fi
	while IFS='|' read -r name image ports; do
		[[ -n "$name" ]] || continue
		name_lower="${name,,}"
		image_lower="${image,,}"
		if [[ "$name_lower" == *iris* || "$image_lower" == *iris* ]]; then
			printf '%s|%s|%s\n' "$name" "$image" "$ports"
		fi
	done <<< "$rows"
}

iris_is_dev_cleanup_target() {
	local name_lower="${1,,}"
	local image_lower="${2,,}"
	local requested_name="${3,,}"
	[[ -n "$requested_name" && "$name_lower" == "$requested_name" ]] || \
		[[ "$name_lower" == *iris* || "$image_lower" == *iris* || "$name_lower" == quantix-app ]]
}

iris_plan_dev_cleanup() {
	local assume_yes="$1"
	local requested_container="$2"
	local storage_mount="$3"
	local rows pods name image pod pod_name response found
	local -A target_container_set=() target_pod_set=() all_pod_set=()
	local -a target_containers=() target_pods=()
	IRIS_CLEANUP_CONTAINERS=()
	IRIS_CLEANUP_PODS=()
	if [[ -z "$storage_mount" ]]; then
		printf 'No IRIS storage mount was selected; refusing development reset.\n' >&2
		return 1
	fi

	if ! rows="$(podman ps --all --format '{{.Names}}|{{.Image}}|{{.PodName}}')"; then
		printf 'Could not list Podman containers for development cleanup.\n' >&2
		return 1
	fi
	if ! pods="$(podman pod ps --format '{{.Name}}')"; then
		printf 'Could not list Podman pods for development cleanup.\n' >&2
		return 1
	fi

	while IFS= read -r pod_name; do
		[[ -n "$pod_name" ]] && all_pod_set["$pod_name"]=1
	done <<< "$pods"
	while IFS='|' read -r name image pod; do
		[[ -n "$name" ]] || continue
		if iris_is_dev_cleanup_target "$name" "$image" "$requested_container"; then
			if [[ -n "$pod" && "$pod" != -- && "$pod" != N/A ]]; then
				target_pod_set["$pod"]=1
			else
				target_container_set["$name"]=1
			fi
		fi
	done <<< "$rows"
	if [[ -n "${all_pod_set[quantix-pod]:-}" ]]; then
		target_pod_set[quantix-pod]=1
	fi

	for pod_name in "${!target_pod_set[@]}"; do
		target_pods+=("$pod_name")
	done
	for name in "${!target_container_set[@]}"; do
		target_containers+=("$name")
	done
	if ((${#target_pods[@]} > 0)); then
		mapfile -t target_pods < <(printf '%s\n' "${target_pods[@]}" | sort)
	fi
	if ((${#target_containers[@]} > 0)); then
		mapfile -t target_containers < <(printf '%s\n' "${target_containers[@]}" | sort)
	fi
	IRIS_CLEANUP_PODS=("${target_pods[@]}")
	IRIS_CLEANUP_CONTAINERS=("${target_containers[@]}")

	if ((${#IRIS_CLEANUP_PODS[@]} == 0 && ${#IRIS_CLEANUP_CONTAINERS[@]} == 0)); then
		printf 'No existing IRIS/Quantix containers or quantix-pod found.\n'
	else
		printf 'Existing development-related resources selected for removal:\n'
		for name in "${IRIS_CLEANUP_CONTAINERS[@]}"; do
			printf '  container: %s\n' "$name"
		done
		for pod_name in "${IRIS_CLEANUP_PODS[@]}"; do
			printf '  pod: %s (removing this pod also removes every container in it)\n' "$pod_name"
			found=0
			while IFS='|' read -r name image pod; do
				if [[ "$pod" == "$pod_name" && -n "$name" ]]; then
					printf '    container: %s%s\n' "$name" \
						"$(if iris_is_dev_cleanup_target "$name" "$image" "$requested_container"; then printf ' [matched IRIS/Quantix]'; else printf ' [also removed]'; fi)"
					found=1
				fi
			done <<< "$rows"
			((found == 1)) || printf '    (no containers listed)\n'
		done
	fi
	printf 'Persistent storage selected for reset: %s\n' "$storage_mount"
	printf 'WARNING: This permanently deletes /durable/iris in the selected storage; other files in the storage root are preserved.\n'
	if [[ "$assume_yes" == 1 ]]; then
		return 0
	fi
	if [[ ! -t 0 ]]; then
		printf 'Refusing destructive cleanup without a terminal; review the targets and storage, then rerun with --yes to confirm.\n' >&2
		return 1
	fi
	IFS= read -r -p 'Remove the listed containers and pods, and permanently erase the selected development IRIS data? [y/N]: ' response || return 1
	case "${response,,}" in
		y|yes) ;;
		*) printf 'Cleanup cancelled; no containers, pods, or data were removed.\n' >&2; return 1 ;;
	esac
}

iris_remove_dev_cleanup() {
	local pod_name container
	for pod_name in "${IRIS_CLEANUP_PODS[@]}"; do
		printf 'Removing pod %s...\n' "$pod_name"
		if ! podman pod rm --force "$pod_name"; then
			printf 'Failed to remove pod %s; development startup aborted.\n' "$pod_name" >&2
			return 1
		fi
	done
	for container in "${IRIS_CLEANUP_CONTAINERS[@]}"; do
		printf 'Removing container %s...\n' "$container"
		if ! podman rm --force "$container"; then
			printf 'Failed to remove container %s; development startup aborted.\n' "$container" >&2
			return 1
		fi
	done
}

iris_reset_dev_storage() {
	local storage_mount="${IRIS_STORAGE_MOUNT:-}"
	local image="${IRIS_IMAGE:-docker.io/intersystems/iris-community:latest-cd}"
	if [[ -z "$storage_mount" ]]; then
		printf 'No IRIS storage mount was selected; refusing development reset.\n' >&2
		return 1
	fi
	printf 'Permanently clearing /durable/iris in the selected development storage...\n'
	if ! podman run --rm --user 0:0 --volume "$storage_mount" \
		--entrypoint /bin/sh "$image" -eu -c 'rm -rf -- /durable/iris'; then
		printf 'Could not clear /durable/iris in the selected development storage; startup aborted.\n' >&2
		return 1
	fi
}

iris_resolve_dev_container() {
	local explicit="$1"
	local default_name="$2"
	local candidates row name image ports count=0 selection
	if [[ "$explicit" == 1 ]]; then
		return 0
	fi
	if podman container exists "$default_name"; then
		IRIS_CONTAINER="$default_name"
		return 0
	fi
	if ! candidates="$(iris_running_containers)"; then
		return 1
	fi
	if [[ -z "$candidates" ]]; then
		IRIS_CONTAINER="$default_name"
		return 0
	fi
	if [[ ! -t 0 ]]; then
		printf 'Running IRIS containers were found. Set IRIS_CONTAINER to select one explicitly:\n%s\n' "$candidates" >&2
		return 1
	fi
	printf 'Running IRIS containers were found. Selecting one will update its IRIS credentials and set System Mode to Development System.\n' >&2
	while IFS='|' read -r name image ports; do
		[[ -n "$name" ]] || continue
		count=$((count + 1))
		printf '  %d) %s (image: %s; ports: %s)\n' "$count" "$name" "$image" "${ports:-none}"
	done <<< "$candidates"
	IFS= read -r -p 'Select an IRIS container by number: ' selection || return 1
	if [[ ! "$selection" =~ ^[0-9]+$ ]] || ((selection < 1 || selection > count)); then
		printf 'Invalid IRIS container selection.\n' >&2
		return 1
	fi
	count=0
	while IFS='|' read -r name image ports; do
		[[ -n "$name" ]] || continue
		count=$((count + 1))
		if ((count == selection)); then
			IRIS_CONTAINER="$name"
			return 0
		fi
	done <<< "$candidates"
	return 1
}

iris_select_storage() {
	local selected="${IRIS_DATA_DIR:-}"
	if [[ ! ${IRIS_DATA_DIR+x} && -t 0 ]]; then
		printf 'IRIS data storage: enter an absolute host directory, or leave blank to use Podman volume %s.\n' "$IRIS_VOLUME" >&2
		IFS= read -r -p 'Host directory: ' selected || return 1
	fi

	if [[ -z "$selected" ]]; then
		IRIS_STORAGE_MOUNT="${IRIS_VOLUME}:/durable"
		return 0
	fi
	if [[ "$selected" != /* || "$selected" == *:* ]]; then
		printf 'IRIS_DATA_DIR must be an absolute directory path without colons.\n' >&2
		return 1
	fi
	if ! mkdir -p -- "$selected"; then
		printf 'Could not create IRIS data directory: %s\n' "$selected" >&2
		return 1
	fi
	if ! selected="$(cd -- "$selected" && pwd -P)"; then
		printf 'Could not resolve IRIS data directory: %s\n' "$selected" >&2
		return 1
	fi
	if [[ ! -w "$selected" ]]; then
		printf 'IRIS data directory is not writable by the current user: %s\n' "$selected" >&2
		return 1
	fi
	IRIS_DATA_DIR="$selected"
	IRIS_STORAGE_MOUNT="${IRIS_DATA_DIR}:/durable:Z"
}

iris_reuse_dev_storage() {
	local container="$1"
	local mount_type mount_name mount_source
	if ! mount_type="$(podman container inspect --format '{{range .Mounts}}{{if eq .Destination "/durable"}}{{.Type}}{{end}}{{end}}' "$container")"; then
		printf 'Could not inspect /durable storage on existing development container %s.\n' "$container" >&2
		return 1
	fi
	case "$mount_type" in
		bind)
			if ! mount_source="$(podman container inspect --format '{{range .Mounts}}{{if eq .Destination "/durable"}}{{.Source}}{{end}}{{end}}' "$container")"; then
				printf 'Could not inspect the host data directory on %s.\n' "$container" >&2
				return 1
			fi
			if [[ "$mount_source" != /* || ! -d "$mount_source" ]]; then
				printf 'Existing development container %s has an invalid /durable host directory: %s\n' \
					"$container" "$mount_source" >&2
				return 1
			fi
			IRIS_DATA_DIR="$mount_source"
			printf 'Reusing the existing development data directory %s\n' "$IRIS_DATA_DIR"
			;;
		volume)
			if ! mount_name="$(podman container inspect --format '{{range .Mounts}}{{if eq .Destination "/durable"}}{{.Name}}{{end}}{{end}}' "$container")"; then
				printf 'Could not inspect the Podman data volume on %s.\n' "$container" >&2
				return 1
			fi
			if [[ -z "$mount_name" ]]; then
				printf 'Existing development container %s has no named /durable volume.\n' "$container" >&2
				return 1
			fi
			IRIS_VOLUME="$mount_name"
			printf 'Reusing the existing development data volume %s\n' "$IRIS_VOLUME"
			;;
		*)
			printf 'Existing development container %s has no supported /durable storage mount.\n' "$container" >&2
			return 1
			;;
	esac
}

iris_assert_storage_compatible() {
	local container="$1"
	local actual_type actual_name actual_source
	if ! actual_type="$(podman container inspect --format '{{range .Mounts}}{{if eq .Destination "/durable"}}{{.Type}}{{end}}{{end}}' "$container")"; then
		printf 'Could not inspect /durable storage on existing IRIS container %s.\n' "$container" >&2
		return 1
	fi

	if [[ -n "${IRIS_DATA_DIR:-}" ]]; then
		if ! actual_source="$(podman container inspect --format '{{range .Mounts}}{{if eq .Destination "/durable"}}{{.Source}}{{end}}{{end}}' "$container")"; then
			printf 'Could not inspect /durable storage on existing IRIS container %s.\n' "$container" >&2
			return 1
		fi
		if [[ "$actual_type" == bind && "$actual_source" == "$IRIS_DATA_DIR" ]]; then
			return 0
		fi
	else
		if ! actual_name="$(podman container inspect --format '{{range .Mounts}}{{if eq .Destination "/durable"}}{{.Name}}{{end}}{{end}}' "$container")"; then
			printf 'Could not inspect /durable storage on existing IRIS container %s.\n' "$container" >&2
			return 1
		fi
		if [[ "$actual_type" == volume && "$actual_name" == "$IRIS_VOLUME" ]]; then
			return 0
		fi
	fi

	if [[ -n "${IRIS_DATA_DIR:-}" ]]; then
		printf 'IRIS container %s uses different /durable storage; selected directory is %s. Remove/recreate the container to change mounts (data is not moved).\n' \
			"$container" "$IRIS_DATA_DIR" >&2
	else
		printf 'IRIS container %s does not use the selected Podman volume %s for /durable. Remove/recreate the container to change mounts (data is not moved).\n' \
			"$container" "$IRIS_VOLUME" >&2
	fi
	return 1
}

wait_for_iris() {
	local container="$1"
	local waited=0
	printf 'Waiting for IRIS container %s (timeout: %ss)...\n' "$container" "$IRIS_READY_TIMEOUT"
	while ((waited < IRIS_READY_TIMEOUT)); do
		if printf 'halt\n' | podman exec -i "$container" iris session IRIS -U %SYS >/dev/null 2>&1; then
			printf 'IRIS is ready.\n'
			return 0
		fi
		sleep 2
		waited=$((waited + 2))
	done
	printf 'IRIS container %s did not become ready within %ss.\n' "$container" "$IRIS_READY_TIMEOUT" >&2
	return 1
}

provision_iris() {
	local container="$1"
	local system_mode="${2:-}"
	local startup_settings=""
	case "$system_mode" in
		'') ;;
		DEVELOPMENT) startup_settings=$'\n[Startup]\nSystemMode=DEVELOPMENT' ;;
		*)
			printf 'Unsupported IRIS System Mode: %s\n' "$system_mode" >&2
			return 1
			;;
	esac
	printf 'Applying Quantix IRIS configuration in %s...\n' "$container"
	podman exec -i "$container" sh -eu -c '
		umask 077
		merge_file=$(mktemp /tmp/quantix-iris-merge.XXXXXX)
		cleanup() { rm -f "$merge_file"; }
		trap cleanup EXIT
		cat > "$merge_file"
		iris merge IRIS "$merge_file"
	' <<EOF
[Actions]
CreateResource:Name=%DB_${QUANTIX_IRIS_DATABASE},Description="Quantix application database"
CreateDatabase:Name=${QUANTIX_IRIS_DATABASE},Directory=/durable/iris/mgr/${QUANTIX_IRIS_DATABASE},ResourceName=%DB_${QUANTIX_IRIS_DATABASE}
CreateNamespace:Name=${QUANTIX_IRIS_NAMESPACE},Globals=${QUANTIX_IRIS_DATABASE},Routines=${QUANTIX_IRIS_DATABASE}
CreateRole:Name=${QUANTIX_IRIS_ROLE},Resources=%DB_${QUANTIX_IRIS_DATABASE}:RW
GrantAdminPrivilege:Grantee=${QUANTIX_IRIS_ROLE},Namespace=${QUANTIX_IRIS_NAMESPACE},AdminPriv="%DB_OBJECT_DEFINITION,%BUILD_INDEX"
${startup_settings}
EOF
	podman exec -i "$container" sh -eu -c '
		umask 077
		user_script=$(mktemp /tmp/quantix-iris-user.XXXXXX)
		cleanup() { rm -f "$user_script"; }
		trap cleanup EXIT
		cat > "$user_script"
		if ! iris session IRIS -U %SYS < "$user_script" >/dev/null 2>&1; then
			printf "IRIS user provisioning failed; inspect the IRIS logs for details.\n" >&2
			exit 1
		fi
	' <<EOF
Set username="_SYSTEM"
Set properties("Password")="${IRIS_SYS_PASSWORD}"
Set status=##class(Security.Users).Modify(username,.properties)
If \$SYSTEM.Status.IsError(status) { Do \$SYSTEM.Status.DisplayError(status) Halt 1 }
Kill properties
Set username="${QUANTIX_IRIS_USERNAME}"
Set exists=##class(Security.Users).Exists(username,.user,.status)
If exists=0 {
  If status'="" { Do \$SYSTEM.Status.DisplayError(status) Halt 1 }
  Set properties("Roles")="%SQL,${QUANTIX_IRIS_ROLE}"
  Set properties("Password")="${QUANTIX_IRIS_PASSWORD}"
  Set properties("PasswordNeverExpires")=1
  Set properties("Enabled")=1
  Set status=##class(Security.Users).Create(username,.properties)
  If \$SYSTEM.Status.IsError(status) { Do \$SYSTEM.Status.DisplayError(status) Halt 1 }
} Else {
  Set status=##class(Security.Users).Get(username,.properties)
  If \$SYSTEM.Status.IsError(status) { Do \$SYSTEM.Status.DisplayError(status) Halt 1 }
  Set properties("Roles")="%SQL,${QUANTIX_IRIS_ROLE}"
  Set properties("Password")="${QUANTIX_IRIS_PASSWORD}"
  Set properties("PasswordNeverExpires")=1
  Set properties("Enabled")=1
  Set status=##class(Security.Users).Modify(username,.properties)
  If \$SYSTEM.Status.IsError(status) { Do \$SYSTEM.Status.DisplayError(status) Halt 1 }
}
Halt
EOF
	printf 'IRIS setup complete. The _SYSTEM password and Quantix application user credentials were applied.\n'
}