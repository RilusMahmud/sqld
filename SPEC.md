# sqld

A local SQL playground that treats a folder of files as a database. Point it
at a directory; every CSV/JSON/Parquet/etc. becomes a queryable table.
DuckDB does the heavy lifting via subprocess; sqld provides the TUI, file
discovery, history, and ergonomics.

## Goals

- Zero-setup querying of a folder of data files. `sqld ~/some/data/` works.
- Minimal but real TUI: SQL input, results table, query history.
- Pure Go binary. No CGO. The only runtime dependency is the `duckdb` CLI
  on PATH.
- Persistent query history across sessions, project-scoped.
- Fast for files up to a few GB; correctness for everything DuckDB supports.

## Non-goals

- Embedding DuckDB. We shell out. CGO is off the table.
- Editing data files. Read-only, period. `INSERT/UPDATE/DELETE/ATTACH` against
  source files is rejected.
- Multi-user / shared sessions. Single user, single terminal.
- A proper IDE. No multi-tab editor, no LSP, no inline error squiggles.
- Schema migrations, version control of data, lineage tracking. Out of scope.
- Cloud connectors (S3, GCS, R2). v1 is local-only; URLs may be added later
  as a single flag, but v1 rejects them.

## How it works (one paragraph)

`sqld <dir>` walks the directory, finds files DuckDB can read, registers
each as a view (`CREATE VIEW <table> AS SELECT * FROM read_csv_auto('...')`
etc.) inside a single DuckDB session. The session is a persistent
`duckdb --json` subprocess started in interactive mode; sqld writes SQL
to its stdin and reads JSON-formatted results from stdout. The TUI is
bubbletea: top half is a multiline SQL editor (textarea), bottom half is a
results table (bubbles/table) and a history list. History is persisted to
a SQLite file under the user's data dir.

## File discovery

On startup, walk the target directory (default: cwd) up to a configurable
depth (default 3). Recognized extensions become tables:

| Extension(s)       | DuckDB function          | Default name                |
| ---                | ---                      | ---                         |
| `.csv`, `.tsv`     | `read_csv_auto`          | basename, sluggified        |
| `.json`            | `read_json_auto`         | basename, sluggified        |
| `.jsonl`, `.ndjson`| `read_json_auto` (lines) | basename, sluggified        |
| `.parquet`         | `read_parquet`           | basename, sluggified        |
| `.xlsx`            | `read_xlsx`              | basename, sluggified        |
| `.arrow`, `.feather` | `read_arrow`           | basename, sluggified        |

A "sluggified" basename: lowercase, replace non-alphanumeric runs with `_`,
trim leading/trailing `_`, prefix `_` if it starts with a digit. Collisions
are resolved by appending `_2`, `_3`, etc. The file extension is dropped
unless that would cause a collision (e.g. `users.csv` and `users.json` →
`users_csv` and `users_json`).

Files matching `.gitignore` patterns in the root are skipped. Hidden files
(leading dot) are skipped unless `--hidden`. Files larger than `--max-file`
(default 5 GB) are skipped with a warning. Symlinks are not followed.

The view registration uses **absolute paths** so queries work regardless
of the working directory. CSV/JSON inference happens lazily when the view
is first queried, not at registration time.

## Commands

```
sqld [path]                    launch TUI on path (default cwd)
sqld query 'SELECT ...' [path] one-shot query, prints to stdout
sqld ls [path]                 list discovered tables, no TUI
sqld schema <table> [path]     print table schema (DESCRIBE)
sqld history                   dump full history as JSON
```

The TUI is the primary interface; the other subcommands exist for scripting
and debugging.

### `sqld [path]` flags

| Flag             | Default                 | Meaning                                     |
| ---              | ---                     | ---                                         |
| `--depth`        | 3                       | Max walk depth (1 = top level only)         |
| `--hidden`       | false                   | Include dotfiles                            |
| `--max-file`     | 5 GB                    | Skip files larger than this                 |
| `--include`      | (none)                  | Glob to include (repeatable)                |
| `--exclude`      | (none)                  | Glob to exclude (repeatable)                |
| `--duckdb`       | `duckdb` (from PATH)    | Path to DuckDB binary                       |
| `--memory`       | 0                       | DuckDB `memory_limit` (0 = DuckDB default)  |
| `--threads`      | 0                       | DuckDB `threads` (0 = DuckDB default)       |
| `--init-sql`     | (none)                  | File of SQL to run before any user query    |
| `--read-only`    | true                    | Reject mutating statements                  |
| `--no-history`   | false                   | Don't read or write history                 |

### `sqld query`

```
sqld query 'SELECT * FROM users LIMIT 10' ~/data/         # human table
sqld query --json 'SELECT count(*) FROM events' ~/data/   # JSON
sqld query --csv  'SELECT * FROM users' ~/data/           # CSV to stdout
```

Same flags as the TUI mode minus history. `--json` / `--csv` / `--tsv`
selects output format. Default is a human-readable table with column
widths chosen from the data.

### `sqld ls`

Prints a table of discovered files with column counts and row counts (the
row count requires querying, can be slow on big folders — `--no-counts`
disables it). Output is also a stable JSON shape with `--json`.

### `sqld schema <table>`

Runs `DESCRIBE <table>` and prints column name, type, nullable, and a
sample value. JSON output via `--json`.

### `sqld history`

Prints all stored history entries as JSON. Mostly for `jq` pipelines and
debugging.

## TUI layout

```
┌─ sqld ─ ~/work/sales-data ── 7 tables ──────────────────────────┐
│ SQL ▸                                                            │
│ select region, sum(amount) as total                              │
│ from orders                                                      │
│ where ts >= '2026-01-01'                                         │
│ group by region                                                  │
│ order by total desc;                                             │
├──────────────────────────────────────────────────────────────────┤
│ Results · 4 rows · 23ms                                          │
│  region    total                                                 │
│  ─────     ────                                                  │
│  EU       412,800                                                │
│  US       389,201                                                │
│  APAC     271,442                                                │
│  LATAM    102,990                                                │
├──────────────────────────────────────────────────────────────────┤
│ History (↑/↓ navigate, enter to load, / search)                  │
│  17:42  select region, sum(amount) from orders ...               │
│  17:39  describe orders                                          │
│  17:38  select count(*) from events                              │
└──────────────────────────────────────────────────────────────────┘
[ctrl-enter] run · [ctrl-l] clear · [ctrl-h] history · [?] help · [q] quit
```

Three panes, top to bottom: SQL editor, results, history. Focus rotates
with `tab`. Resize: results pane grows when SQL pane is empty; SQL pane
grows when actively typing.

### Keys

| Key                  | Action                                                 |
| ---                  | ---                                                    |
| `ctrl+space`         | Run query (most terminals can't send distinct `ctrl+enter`; key code is `ctrl+@`) |
| `ctrl+l`             | Clear results pane                                     |
| `ctrl+k`             | Clear SQL editor                                       |
| `ctrl+h`             | Focus history pane                                     |
| `tab` / `shift+tab`  | Cycle pane focus                                       |
| `up`/`down` (history)| Navigate entries                                       |
| `enter` (history)    | Load entry into SQL editor                             |
| `/` (history)        | Filter history                                         |
| `ctrl+a` (history)   | Toggle current-project / all-projects                  |
| `ctrl+e`             | Export results (CSV file via prompt)                   |
| `?`                  | Help overlay                                           |
| `ctrl+c`             | Cancel running query (or quit when idle)               |

The SQL editor accepts multiline input. `ctrl+space` runs the entire buffer
(or a selection if one exists — selection is M3 stretch). Standard textarea
movement: `ctrl+a/e` line start/end, `ctrl+w` delete word, etc.

## Result handling

DuckDB CLI is invoked with `-json` mode for machine output. sqld parses each
result as `[{"col": "val", ...}, ...]`. For the TUI, results are streamed
into the table widget as they arrive — the user sees rows fill in. Hard cap
on rows materialized in memory: `--max-rows` (default 10,000). Beyond that,
sqld appends a "showing N of ?" notice and the query continues running so
users see progress; rows past the cap are discarded.

For very wide schemas (50+ columns), the table widget scrolls horizontally
with `left`/`right` keys when focused. Column widths are computed from the
first 100 visible rows, capped at 60 chars per column with truncation.

NULLs render as a dimmed `NULL`. Binary blobs render as `<blob:NN bytes>`.
Timestamps render in the user's local timezone unless the column is
`TIMESTAMP WITH TIME ZONE`, in which case the offset is shown.

## DuckDB session management

One persistent `duckdb` subprocess per sqld instance. Started with:

```
duckdb -json :memory:
SET memory_limit='..'; SET threads=..;
SET disabled_filesystems='HTTPFileSystem,S3FileSystem,GCSFileSystem,AzureBlobStorageFileSystem';
```

`-json` mode emits each query result as a JSON array on stdout. We read
to a sentinel: DuckDB prints a final empty line / specific marker after
each query in interactive mode. The framing is the trickiest piece of
this project — see "Subprocess framing" below.

The session is created lazily on first query. Restart on crash with a one-time
"DuckDB crashed; reconnecting" notice in the TUI. The same restart path
runs after a query is abandoned mid-read (ctrl+c), since the orphaned
read goroutine would otherwise race the next query for sentinel detection.

`disabled_filesystems` blocks remote filesystems so users can't bypass
the discovery model with raw `read_csv('https://...')`. We initially used
`enable_external_access=false`; in DuckDB ≥1.0 that also blocks local
files, which broke the whole point.

## Subprocess framing (the hard part)

DuckDB's CLI in `-json` mode does not have a built-in record separator
between query results. Two viable approaches; CLAUDE.md instructs Claude
Code to start with (1) and fall back to (2) if it doesn't work cleanly:

1. **Sentinel queries.** After every user query, sqld appends a marker
   query whose result is unique and recognizable, e.g.
   `SELECT '__sqld_done_<random_uuid>__' AS sentinel;`. Stream stdout
   line-by-line, accumulate JSON, finalize when the sentinel appears.
   Errors are written to stderr — read both streams.

2. **One subprocess per query.** Start `duckdb -json -c "<sql>"` for each
   query. Slower (process startup + view re-registration on each call) but
   trivially correct. Mitigated by emitting the view registration as a
   single SQL block via `-init` file.

Pick (1). Document in code why the sentinel pattern exists.

## History

Stored in `${XDG_DATA_HOME:-~/.local/share}/sqld/history.db` (a SQLite
file via `modernc.org/sqlite` — pure Go, no CGO).

Schema:

```sql
CREATE TABLE entries (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  ts          TEXT NOT NULL,           -- ISO8601 UTC
  project     TEXT NOT NULL,           -- absolute path of root dir
  sql         TEXT NOT NULL,
  duration_ms INTEGER,
  rows        INTEGER,                 -- result row count, NULL on error
  error       TEXT                     -- error message, NULL on success
);
CREATE INDEX entries_project_ts ON entries(project, ts DESC);
```

Per-project history filtering: the TUI shows only entries for the current
root by default, with a key (`ctrl+a`) to toggle "all projects". Maximum
retained entries: 10,000 globally; older entries are pruned on startup.

`--no-history` disables both reads and writes — useful for sensitive data.

## Read-only enforcement

By default, mutating statements are rejected. The check is a regex on the
trimmed first non-comment token:

```
^(INSERT|UPDATE|DELETE|DROP|TRUNCATE|ALTER|CREATE|COPY\s+\S+\s+TO|ATTACH|DETACH|PRAGMA|SET)
```

`SET` is allowed only for whitelisted variables (mainly DuckDB pragmas
that affect query behavior, not state mutations).

`--read-only=false` disables the check. The flag is documented as "use
at your own risk; sqld is designed for exploration, not data engineering."

## Error handling

A query error from DuckDB is printed in the results pane, not as a modal:

```
Error · 12ms
  Catalog Error: Table with name "ordrs" does not exist!
  Did you mean "orders"?
```

The DuckDB error message is shown verbatim. sqld does not try to
"helpfully" rewrite errors.

Subprocess crash: TUI shows a banner, history records the failed query
with `error="duckdb subprocess crashed"`, and the next query starts a fresh
subprocess.

## Architecture

```
cmd/sqld/
  main.go                # cobra root
  tui.go                 # default subcommand: launch TUI
  query.go               # one-shot query
  ls.go
  schema.go
  history.go

internal/duck/
  client.go              # subprocess lifecycle (start, restart, close)
  framing.go             # sentinel-based result framing
  exec.go                # ExecSQL → []Row | error
  views.go               # generates CREATE VIEW SQL from discovered files
  readonly.go            # mutation detection regex

internal/discover/
  walk.go                # directory walk, gitignore handling
  classify.go            # ext → reader function mapping
  slug.go                # filename → table name + collision resolution

internal/history/
  store.go               # SQLite-backed history (modernc.org/sqlite)
  prune.go               # retention policy

internal/render/
  table.go               # human-readable table for query subcommand
  json.go                # JSON / JSONL output
  csv.go                 # CSV / TSV output

internal/tui/
  model.go               # top-level bubbletea model
  editor.go              # SQL editor pane
  results.go             # results table pane
  history_pane.go        # history list + filter
  styles.go              # lipgloss styles
  keys.go                # key bindings
```

## Concurrency model

The DuckDB client is single-owner: one goroutine sends queries, one drains
results. The TUI orchestrates via bubbletea commands:

```
TUI Update → tea.Cmd → goroutine → duck.Client.Exec(sql) → result msg → TUI Update
```

Multiple in-flight queries are not supported. While a query is running,
the SQL editor is locked (a spinner shows in the results pane). Cancel:
`ctrl+c` in TUI sends `interrupt` to the subprocess (DuckDB CLI honors
SIGINT for query cancellation).

History writes happen synchronously after each query completes. Disk I/O
on each query is fine — history rows are tiny.

## Dependencies

- `github.com/spf13/cobra` — CLI
- `github.com/charmbracelet/bubbletea` — TUI
- `github.com/charmbracelet/bubbles` — table, textarea, viewport widgets
- `github.com/charmbracelet/lipgloss` — styling
- `modernc.org/sqlite` — pure-Go SQLite for history
- `github.com/sabhiram/go-gitignore` — gitignore matching for discovery
- stdlib for everything else (`os/exec`, `bufio`, `encoding/json`)

Runtime: `duckdb` CLI on PATH. Validated at startup; clear error if missing.

## Testing strategy

- `internal/discover` — fixtures: a `testdata/sample/` dir with one of every
  supported file type, gitignored files, hidden files, oversized fakes.
  Verify discovery picks the right tables and skips correctly.
- `internal/discover/slug` — table-driven tests for filename slugging and
  collision resolution.
- `internal/duck/readonly` — table-driven tests for the mutation regex.
  Both happy paths (`SELECT`, `WITH`, `EXPLAIN`) and rejections.
- `internal/duck` integration — requires `duckdb` on PATH. Skipped with
  `t.Skip` if not present so unit tests pass in any environment.
- `internal/history` — unit tests against a temp SQLite file, covering
  insert, list, prune, project filter.
- `internal/render` — golden-file tests for table/JSON/CSV output of a
  fixed input row set.
- TUI: smoke-test the model's `Update` function with synthetic key events;
  no actual rendering checks.

CI runs without DuckDB; integration tests are gated on `which duckdb`. A
`make test-integration` target runs the full suite when DuckDB is available.

## Milestones

**M1 — Discovery and one-shot (Sat AM)**
- File walker, classifier, slug + collision resolution
- View-SQL generator
- DuckDB subprocess client with sentinel framing
- `sqld ls` and `sqld query 'SELECT ...'` working end-to-end
- Read-only enforcement

**M2 — TUI shell (Sat PM)**
- bubbletea model, three panes, focus rotation
- Editor pane (textarea), results pane (table)
- Wire up ctrl+enter to run query
- Spinner / lock during query

**M3 — History + polish (Sun AM)**
- History store (SQLite), per-project filter
- History pane in TUI with arrow nav, enter-to-load, `/` filter
- `sqld history` subcommand
- `sqld schema <table>`

**M4 — Quality (Sun PM)**
- Cancellation via SIGINT to subprocess
- Result row cap with progressive feedback
- Export results (`ctrl+e` → CSV)
- Help overlay
- README with screencasts

**Stretch**
- S3/GCS support (single flag to enable, with explicit warning)
- Saved queries (named, persisted alongside history)
- Result pagination for huge results
- Schema browser sidebar (M3 stretch — moved out of v1 per scope decision)

## Open questions

- Whether `--init-sql` should run before or after view registration. **Resolved:
  after**, so init can refer to the generated views (implemented in
  `cmd/sqld/query.go:buildStartupSQL`).
- Whether to expose DuckDB's `EXPLAIN ANALYZE` specially in the TUI. v1
  treats it as a normal query; results render in the table.
- Whether to reject queries that run for more than N seconds. v1 has no
  timeout — users can ctrl+c. A `--query-timeout` flag is a stretch goal.
- `ctrl+enter` vs `ctrl+space` for run. **Resolved: ctrl+space** (key code
  `ctrl+@`), because most terminals don't transmit a distinct ctrl+enter.
