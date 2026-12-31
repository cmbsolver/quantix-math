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

#### Document archive import

Open **Document Importer** from the navigation menu and upload a `.zip`, `.tar.gz`, or `.tgz` archive. There are no application-imposed limits on compressed archive size, document size, total uncompressed text, or archive entry count. Regular text files in nested folders are imported as individual documents with their relative paths preserved; text detection is based on content, not filename extension, so extensionless text files and text with misleading extensions are handled correctly. Files must contain valid UTF-8 and may contain tabs, line feeds, carriage returns, or form feeds; files with invalid UTF-8 or other control characters (including NUL) are skipped rather than failing the import. Archives are streamed to temporary disk storage and read without extracting archive paths to the filesystem. Links, unsafe paths, duplicate paths, and other non-regular archive entries are rejected. Large archives and documents still require sufficient temporary disk space, memory for the document currently being converted, processing time, and database storage. Temporary archive files are removed after the import completes or fails; an abrupt process or container termination may leave temporary files behind for the container's temporary-storage cleanup.

The original UTF-8 text, its Runeglish conversion, and its rune conversion are stored separately. Conversion applies to ASCII letter runs and preserves other text. Original and Runeglish frequencies count only ASCII `A`–`Z`, case-insensitively; rune frequencies count only symbols in the application's rune inventory. Each representation has its own total and per-character frequency table, and the conversion/frequency tables use database foreign keys to their parent document rows. A failed import keeps any already committed documents and reports its failure and current totals.

The page polls the persisted job status and document summaries every 1.5 seconds; leaving the page does not stop processing, and reopening it loads import history and current progress. An application restart marks unfinished jobs as interrupted rather than automatically resuming them; documents committed before restart remain stored. Use **Reset document tables** to delete import history, originals, conversions, and character counts; the reset is confirmed in the browser, checkpoints DuckDB to reclaim unused database space, leaves unrelated application tables untouched, and is refused while imports are active. If deletion commits but checkpointing fails, the API reports that distinction and another reset can retry compaction. The JSON endpoints are `POST /api/documents/imports` (multipart field `archive`), `GET /api/documents/imports`, `GET /api/documents/imports/:id`, `GET /api/documents/imports/:id/documents`, `GET /api/documents/:id`, and `DELETE /api/documents` (returns `409 Conflict` while an import is active).

Open **Document Reports** to view statistics for all imported documents or select one document. Reports support English, Runeglish, or rune symbols and inclusive minimum/maximum length bounds; English and Runeglish lengths count ASCII letters only, while rune lengths count symbols in the application's rune inventory. Each report includes per-document lengths, document count, total, minimum, maximum, average, and aggregated character frequencies. Use `GET /api/documents/report` with optional `representation` (`english`, `runeglish`, or `runes`), `documentId`, `minLength`, and `maxLength` query parameters.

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

The script does not remove existing containers, pods, volumes, or data. It stops with an error if its target app container name already exists; verify the target and manage it manually before retrying.

---
