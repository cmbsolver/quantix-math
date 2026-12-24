# quantix-math
A set of math utilities for solving the Cicada 3301 puzzle. 

## Getting Started

### Rune calculator PDF export

Use **Export PDF** on the rune calculator to prepare a report containing the input and conversion settings, the Information, Totient, Frequency, and Line Calculation results, plus a separate Prime section for each of the eight highlight selections (All Primes, Prime, Circular Prime, Emirp, Palindromic Prime, Mersenne Prime, Sophie Germain Prime, and Semi-Prime). The export recalculates line totals before opening the browser print dialog; if that request fails, no incomplete report is printed. Choose **Save as PDF** in the print destination. Enable **Background graphics** (or the browser's equivalent) to preserve each selection's prime highlights and coprime colorization; print colors are controlled by browser settings. The calculator's selected highlight is restored after the report is prepared.

### Database

The application uses embedded DuckDB through GORM; no database server, namespace, or database credentials are required. The default database file is `./quantix.duckdb`, configured by `db_path` in `settings/appsettings.json`. Set `QUANTIX_DB_PATH` to override the file location; missing parent directories are created at startup. Keep the database file on persistent storage and run only one Quantix process against a given file.

#### Dictionary import and batching

The initial dictionary import processes records in the application and keeps up to 750 records in memory before committing each batch. Each batch is sent as parameterized SQL statements of up to 32 rows (512 bound values) using `INSERT ... SELECT ... UNION ALL`, all within one transaction for that 750-row commit. A failed batch rolls back while earlier committed batches remain. If an import fails or is interrupted, clear the partial rows from `dictionary_words` before retrying; startup skips loading when it finds any existing rows. The loader reports processing time, database-write time (including batch commits), and the number of successfully inserted rows; import errors stop application startup.

The SQL construction, temporary-database insert, rollback, and query tests run with `go test ./pkg/db ./pkg/db/tables ./pkg/utility/loader`. DuckDB databases used by tests are created under Go's temporary test directories and removed after the tests close them.

#### Development

For local development, install Go and a C compiler such as GCC; DuckDB's Go driver uses CGO. Run the application or its GoLand configuration from the project root so templates and static assets resolve correctly:

```bash
go run .
```

The default database is created as `quantix.duckdb` in the project root and is ignored by Git. To keep it elsewhere, set `QUANTIX_DB_PATH` in the GoLand run configuration, for example `/home/you/data/quantix.duckdb`. Restarting the application preserves the same database; do not use a destructive reset script.

The Docker image uses a CGO-enabled Debian builder and a glibc-compatible runtime for DuckDB. Local `go build` and `go test` also require a working C toolchain.

### Deployment

`cont-only.sh` starts the Quantix container by itself, mounts persistent DuckDB storage at `/data`, and publishes the web application on port `3301` by default. It creates the named Podman volume `quantix-duckdb-data` if no host directory is specified:

```bash
./cont-only.sh
```

For NVMe or other host storage, provide an absolute path and an optional port/image override:

```bash
QUANTIX_DATA_DIR=/mnt/nvme/quantix-data APP_PORT=3301 APP_IMAGE=quay.io/cmbsolver/quantix ./cont-only.sh
```

Other useful settings are `APP_CONTAINER_NAME` (default `quantix-duckdb-app`), `APP_BIND_ADDRESS` (default `0.0.0.0`), and `QUANTIX_DATA_VOLUME` (default `quantix-duckdb-data`). The database file is `/data/quantix.duckdb` inside the container.

The script does not remove existing containers, pods, volumes, or data. It stops with an error if its target app container name already exists; verify the target and manage it manually before retrying. It does not import data from previous SQLite or IRIS databases. Back up any old data and plan a separate migration before switching production traffic.

The `scripts/iris` provisioning and lifecycle scripts have been removed. Any old IRIS containers, pods, database files, and the local ignored `dev.settings.env` file are left untouched by this code change; handle those separately if you no longer need them.

---
