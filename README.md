# quantix-math
A set of math utilities for solving the Cicada 3301 puzzle. 

## Getting Started

### Rune calculator PDF export

Use **Export PDF** on the rune calculator to prepare a report containing the input and conversion settings, the Information, Totient, Frequency, and Line Calculation results, plus a separate Prime section for each of the eight highlight selections (All Primes, Prime, Circular Prime, Emirp, Palindromic Prime, Mersenne Prime, Sophie Germain Prime, and Semi-Prime). The export recalculates line totals before opening the browser print dialog; if that request fails, no incomplete report is printed. Choose **Save as PDF** in the print destination. Enable **Background graphics** (or the browser's equivalent) to preserve each selection's prime highlights and coprime colorization; print colors are controlled by browser settings. The calculator's selected highlight is restored after the report is prepared.

### Database

The application uses InterSystems IRIS through GORM and the community-maintained, alpha `gorm-iris` v0.1.1 dialect. It connects to the `QUANTIX` namespace on `127.0.0.1:1972` by default; the connection settings are in `settings/appsettings.json`. Credentials are not stored in that file. The startup scripts prompt for the application username and password and for a new password for the built-in `_SYSTEM` account. On a fresh IRIS installation, `SYS` is the initial password for `_SYSTEM` (not the username); the prompt sets the new password to use. For unattended runs, provide `IRIS_SYS_PASSWORD`, `QUANTIX_IRIS_USERNAME`, and `QUANTIX_IRIS_PASSWORD` in the environment. The application connection also accepts `QUANTIX_IRIS_HOST`, `QUANTIX_IRIS_PORT`, and `QUANTIX_IRIS_NAMESPACE` overrides.

The scripts create an IRIS database, namespace, SQL-enabled application user, and role. The role has read/write access to the app database and the SQL definition privileges needed by GORM migrations. Every provisioning run applies the supplied `_SYSTEM` password and creates or updates the Quantix account with the supplied password and role; reuse the same credentials when restarting, or enter new ones to rotate them. Application usernames must not be built-in administrator accounts. Passwords must be 8–32 characters using only letters, digits, `_`, `.`, `!`, `@`, `#`, `%`, `+`, `=`, or `-`.

#### Dictionary import and batching

The initial dictionary import processes records in the application and keeps up to 750 records in memory before flushing them. The entire import is committed in one transaction; each flush is sent as parameterized SQL statements of up to 32 rows (512 bound values) using `INSERT ... SELECT ... UNION ALL`, rather than the driver's sequential per-row parameter-set execution. A failure at any point rolls back all rows inserted by that import. This reduces per-batch commit overhead but holds a transaction open for the full import and can increase journal/storage pressure and rollback time. The loader reports processing time, database-write time (including transaction commit), and the number of successfully inserted rows; import errors stop application startup.

The SQL construction and input-reader tests run with `go test ./pkg/db/tables ./pkg/utility/loader`. Live correctness, rollback, and timing checks are opt-in and must use an isolated disposable IRIS database—not a development or production database—because they create the dictionary schema and insert/delete synthetic rows:

```bash
QUANTIX_IRIS_TEST_DSN='iris://user:password@127.0.0.1:1972/QUANTIX' \
	go test ./pkg/db/tables -run '^TestAddDictionaryWordsIRIS$'
QUANTIX_IRIS_TEST_DSN='iris://user:password@127.0.0.1:1972/QUANTIX' \
	go test ./pkg/db/tables -run '^$' -bench 'DictionaryWordsIRIS$' -benchmem
```

The benchmarks compare the optimized insert with the prior GORM `Create` path using synthetic 750-row batches. Keep the DSN private and unset it for normal test runs.

#### Development

Requirements: Podman and the IRIS Community Edition image. Start the database and follow the prompts for the application username, a new `_SYSTEM` password, and the Quantix application password:

```bash
./scripts/iris/dev.sh
```

After readiness and provisioning succeed, `dev.sh` writes a project-root `dev.settings.env` file for local GoLand debugging. It contains the published local IRIS connection and Quantix application credentials, but never the `_SYSTEM` password; it is created with mode `0600` and is ignored by Git. Configure your Go run/debug configuration to load `dev.settings.env` as its environment file, use the project root as the working directory, and run the `quantix-math` package. The file is refreshed on each successful development startup. Do not configure `dev.sh` as an automatic before-launch action: every invocation resets the selected `/durable/iris` data.

To run Quantix manually from a shell instead, load the same settings before starting it:

```bash
set -a
source dev.settings.env
set +a
go run .
```

`scripts/iris/dev.sh` removes existing IRIS/Quantix containers before starting a new standalone development container, binds the SuperServer and Management Portal to loopback, and runs the setup actions. It finds running and stopped containers with `iris` in their name or image, the named Quantix app container, the requested `IRIS_CONTAINER`, and the deployment pod `quantix-pod`; if a matched container belongs to another pod, that whole pod is selected too. The script previews the exact targets and selected storage, then asks for confirmation before removing resources and permanently erasing `/durable/iris` in that storage. This reset occurs on every development start; it does not require a separate flag. Removing a pod removes every container in it, including unrelated containers, so review the preview carefully before confirming. `--yes` skips the confirmation prompt for intentional unattended runs. For example:

```bash
./scripts/iris/dev.sh
./scripts/iris/dev.sh --yes
```

Container and pod removal does not delete the selected storage root itself: only its `/durable/iris` subtree is deleted, so unrelated files at the root remain. When the default development container already exists and neither `IRIS_DATA_DIR` nor `IRIS_VOLUME` is set, the script detects and reuses that container's `/durable` bind mount or named volume before removing it; storage from other detected IRIS containers is not adopted automatically. Otherwise it uses the selected host directory or the development Podman volume `quantix-iris-dev-data`. An interactive storage selection asks where to store data; leave the response blank to use the named volume, or enter an absolute host directory (for example, a directory on an NVMe drive). For unattended runs, set `IRIS_DATA_DIR=/absolute/host/path` before starting the script. Host directories are bind-mounted at `/durable` with a private SELinux label and must be writable by the IRIS container user; run `podman run --rm --entrypoint id "${IRIS_IMAGE:-docker.io/intersystems/iris-community:latest-cd}"` to see its numeric UID/GID, then grant that account access (for example, with an ACL or by changing ownership of the selected directory only). Avoid recursively changing ownership of an existing mount. Without `--yes`, a non-interactive run is refused because it would erase development data, even when no containers or pods need removal.

The Quantix database directory is `/durable/iris/mgr/<DATABASE>` (with the database file in that directory). `mgr` is IRIS's conventional parent for managed database directories; because it is under `/durable`, it persists on the selected host directory or Podman volume. `dev.sh` sets System Mode to `DEVELOPMENT`, which the Management Portal displays as “Development System”; deployment provisioning does not change System Mode. The script prints the actual published port mappings after startup; a newly created container's default Management Portal URL is `http://127.0.0.1:52773/csp/sys/UtilHome.csp`.

The default namespace, database, and username can be changed with `QUANTIX_IRIS_NAMESPACE`, `QUANTIX_IRIS_DATABASE`, and `QUANTIX_IRIS_USERNAME`. Set the three credential environment variables above to skip prompts. Names must use a letter followed by letters, digits, or underscores; built-in administrator names are rejected for the app account.

### Deployment

The project includes a shell script to deploy the application and IRIS in the same Podman pod. It uses the same interactive data-directory prompt and `IRIS_DATA_DIR` environment override as the development script; a blank prompt or a non-interactive run without the override keeps using the named volume `quantix-iris-data`:

#### `cont-only.sh`
For an unattended deployment, set all three credential variables before starting the script; interactive runs prompt for any missing values:

```bash
# Set these securely from your secret manager before launching.
./cont-only.sh
```

Store the credentials securely and reuse them on later runs; supplying different passwords updates the existing IRIS accounts. The script creates `quantix-pod`, provisions IRIS before starting Quantix, and exposes only the web application on port `3301`. IRIS is reachable by the app at `127.0.0.1:1972` inside the shared pod. The IRIS database persists in the Podman volume `quantix-iris-data` when the pod is recreated. Rebuild and publish the Quantix image with this IRIS integration before deploying; set `IRIS_IMAGE` and `APP_IMAGE` to pin the IRIS and Quantix images you want to use.

To rerun setup against an existing IRIS container without starting a new one, use `scripts/iris/provision.sh <container-name>`; it uses the same prompts and updates both passwords as supplied.

The existing `quantix.db` SQLite file is not imported or deleted by these changes. Back up and migrate any existing data separately before switching production traffic.

---
