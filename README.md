# sqld

A local SQL playground over a folder of data files. Treats CSVs, JSONs,
Parquets, and more as queryable tables. DuckDB does the heavy lifting via
subprocess; sqld provides discovery, history, and a TUI.

See [SPEC.md](./SPEC.md) for the full design and [CLAUDE.md](./CLAUDE.md)
for contribution rules.

## Status

- M1 (discovery, view registration, one-shot queries, read-only enforcement) — done
- M2 (TUI shell: editor, results, spinner, ctrl+space dispatch) — done
- M3 (history store + per-project history pane with filter / scope toggle) — done
- M4 (SIGINT cancel, --max-rows, ctrl+e CSV export, help overlay) — done

## Requirements

- Go 1.22+
- DuckDB CLI 0.10.0+ on PATH (`brew install duckdb`)

## Quick start

```sh
make build

./bin/sqld ls testdata/sample
./bin/sqld query 'SELECT u.name, sum(o.amount) AS spent
                  FROM users u JOIN orders o ON o.user_id = u.id
                  GROUP BY u.name ORDER BY spent DESC' testdata/sample

./bin/sqld query --json 'SELECT count(*) FROM events' testdata/sample

./bin/sqld schema users testdata/sample
./bin/sqld history
```

## Commands

```
sqld [path]                    launch TUI on path (default cwd)
sqld query <sql> [path]        one-shot query (--json/--csv/--tsv)
sqld ls [path]                 list discovered tables (--no-counts/--json)
sqld schema <table> [path]     describe a table (--json)
sqld history                   dump history as JSON (--project, --limit)
```

Most discovery / DuckDB flags are shared: `--depth`, `--hidden`, `--max-file`,
`--include`, `--exclude`, `--duckdb`, `--memory`, `--threads`, `--init-sql`,
`--read-only`, `--no-history`, `--no-color`, `--max-rows`. See `sqld --help`.

## TUI keys

| Key                 | Action                                    |
| ---                 | ---                                       |
| ctrl+space          | Run query                                 |
| ctrl+c              | Cancel running query / quit when idle     |
| tab / shift+tab     | Cycle pane focus                          |
| ctrl+l              | Clear results pane                        |
| ctrl+k              | Clear SQL editor                          |
| ctrl+h              | Focus history                             |
| ctrl+e              | Export results to CSV                     |
| ↑/↓ + enter         | Navigate / load history entry             |
| / (in history)      | Filter history                            |
| ctrl+a (in history) | Toggle current-project / all-projects     |
| ?                   | Help overlay                              |

Note: most terminals can't send a distinct `ctrl+enter`; sqld uses
`ctrl+space` (key code `ctrl+@`) for query submission.

## Read-only by default

`INSERT/UPDATE/DELETE/DROP/CREATE/ATTACH/COPY...TO/PRAGMA/SET` are rejected
unless you pass `--read-only=false`. The check is a regex; safe `SET`
variables (memory_limit, threads, etc.) are whitelisted.

## Releasing

Releases are produced by [GoReleaser](https://goreleaser.com) and published
to the GitHub [Releases page](https://github.com/RilusMahmud/sqld/releases).
Each release ships archives for `linux/amd64`, `linux/arm64`, `darwin/amd64`,
`darwin/arm64` plus a `checksums.txt` (SHA-256).

Two ways to cut a release:

- **Tag push (canonical):**

  ```sh
  git tag -a v0.1.0 -m "v0.1.0"
  git push origin v0.1.0
  ```

  The `release` workflow runs goreleaser and creates the GitHub release.

- **Manual dispatch:** GitHub → Actions → "release" → "Run workflow" →
  enter a tag (must match `v<major>.<minor>.<patch>[-suffix]`). The
  workflow creates and pushes the tag inline, then runs goreleaser in
  the same job.

Test the goreleaser config locally without publishing:

```sh
goreleaser check
goreleaser release --snapshot --clean --skip=publish
ls dist/
```

## License

MIT — see [LICENSE](./LICENSE).
