package duck

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Client is a persistent DuckDB subprocess driving the user's session.
//
// One Client is owned by exactly one goroutine. Concurrent calls to Exec
// are not safe; callers must serialize.
type Client struct {
	cfg     ClientConfig
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  *bufio.Reader
	stderrW *stderrWatcher

	startMu sync.Mutex
	started bool

	// unhealthy is set when a query was abandoned mid-read (ctx cancelled
	// or interrupted) and the subprocess may have leftover output queued.
	// The next Exec restarts the subprocess before sending new SQL so the
	// orphaned reader goroutine can't steal the new query's sentinel.
	unhealthy bool

	version Version
}

// Version returns the detected DuckDB version. Zero value before Start.
func (c *Client) Version() Version { return c.version }

// ClientConfig configures the DuckDB subprocess.
type ClientConfig struct {
	Binary       string // path to duckdb (default "duckdb")
	MemoryLimit  string // e.g. "4GB"; empty = DuckDB default
	Threads      int    // 0 = DuckDB default
	StartupSQL   string // SQL to run before any user query (e.g. view registration)
	StartTimeout time.Duration
}

// NewClient returns an unstarted client. Call Start before Exec.
func NewClient(cfg ClientConfig) *Client {
	if cfg.Binary == "" {
		cfg.Binary = "duckdb"
	}
	if cfg.StartTimeout == 0 {
		cfg.StartTimeout = 10 * time.Second
	}
	return &Client{cfg: cfg}
}

// Start launches the DuckDB subprocess and runs StartupSQL.
//
// Before launching, Start verifies that the duckdb binary is present and
// at least MinDuckDBVersion. A clear error is returned otherwise so the
// caller can show a friendly message rather than waiting for a cryptic
// pipe failure later.
func (c *Client) Start(ctx context.Context) error {
	c.startMu.Lock()
	defer c.startMu.Unlock()
	if c.started {
		return nil
	}
	return c.startLocked(ctx)
}

// startLocked is the unsynchronized core of Start, also reused by
// restartLocked after a cancel-induced restart. The caller must hold
// startMu.
func (c *Client) startLocked(ctx context.Context) error {
	if c.version == (Version{}) {
		v, err := ProbeVersion(ctx, c.cfg.Binary)
		if err != nil {
			return fmt.Errorf("duckdb binary check: %w (install duckdb >=%s and ensure it's on PATH)", err, MinDuckDBVersion)
		}
		if v.LessThan(MinDuckDBVersion) {
			return fmt.Errorf("duckdb %s is too old; sqld requires >=%s", v, MinDuckDBVersion)
		}
		c.version = v
	}
	args := []string{"-json", ":memory:"}
	cmd := exec.CommandContext(ctx, c.cfg.Binary, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("stdout: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("stderr: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start duckdb: %w", err)
	}
	c.cmd = cmd
	c.stdin = stdin
	c.stdout = bufio.NewReaderSize(stdout, 1<<20)
	c.stderrW = newStderrWatcher(stderr)

	// Configure session.
	var setup strings.Builder
	if c.cfg.MemoryLimit != "" {
		fmt.Fprintf(&setup, "SET memory_limit='%s';\n", escapeSQLString(c.cfg.MemoryLimit))
	}
	if c.cfg.Threads > 0 {
		fmt.Fprintf(&setup, "SET threads=%d;\n", c.cfg.Threads)
	}
	// Block remote filesystems so users can't accidentally pull from
	// HTTP/S3/etc. via raw read_csv('https://…'). enable_external_access
	// would also block local reads in DuckDB >=1.0, so we use the more
	// targeted disabled_filesystems list.
	setup.WriteString("SET disabled_filesystems='HTTPFileSystem,S3FileSystem,GCSFileSystem,AzureBlobStorageFileSystem';\n")
	if c.cfg.StartupSQL != "" {
		setup.WriteString(c.cfg.StartupSQL)
		if !strings.HasSuffix(c.cfg.StartupSQL, "\n") {
			setup.WriteString("\n")
		}
	}
	if setup.Len() > 0 {
		// Run startup as a single Exec so we get a sentinel-framed response.
		if _, err := c.execLocked(ctx, setup.String()); err != nil {
			_ = c.Close()
			return fmt.Errorf("startup sql: %w", err)
		}
	}
	c.started = true
	return nil
}

// Cancel sends os.Interrupt to the DuckDB subprocess. The CLI honors
// SIGINT to abort the in-flight query while keeping the session alive.
//
// Returns nil if the subprocess has already exited.
func (c *Client) Cancel() error {
	if c.cmd == nil || c.cmd.Process == nil {
		return nil
	}
	if err := c.cmd.Process.Signal(os.Interrupt); err != nil {
		return fmt.Errorf("signal: %w", err)
	}
	return nil
}

// Close terminates the subprocess. Safe to call multiple times.
func (c *Client) Close() error {
	if c.cmd == nil {
		return nil
	}
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	// Give it a moment to exit cleanly, then kill.
	done := make(chan error, 1)
	go func() { done <- c.cmd.Wait() }()
	select {
	case err := <-done:
		c.cmd = nil
		return err
	case <-time.After(2 * time.Second):
		_ = c.cmd.Process.Kill()
		<-done
		c.cmd = nil
		return errors.New("duckdb killed after timeout")
	}
}

// Result is one query result.
type Result struct {
	// Columns is the ordered list of column names. May be empty for
	// statements that don't return rows (e.g. CREATE VIEW).
	Columns []string
	// Rows is the materialized result rows. Each row is a slice in
	// column order. Values are raw JSON-decoded — strings, numbers,
	// booleans, nil, or nested values for STRUCT/LIST.
	Rows [][]any
}

// Exec runs sql and returns a single Result. It uses sentinel-based framing
// so multiple statements separated by `;` are coalesced into one Result —
// only the last statement's rows are returned (DuckDB CLI behavior).
//
// If the previous Exec was abandoned (cancelled or interrupted), the
// subprocess is restarted transparently before this call writes its SQL.
func (c *Client) Exec(ctx context.Context, sql string) (*Result, error) {
	c.startMu.Lock()
	defer c.startMu.Unlock()
	if !c.started {
		return nil, errors.New("duck client: not started")
	}
	if c.unhealthy {
		if err := c.restartLocked(ctx); err != nil {
			return nil, fmt.Errorf("restart after cancel: %w", err)
		}
	}
	res, err := c.execLocked(ctx, sql)
	if err != nil && ctx.Err() != nil {
		// Context cancelled — the read goroutine is still blocked on the
		// reader. Mark unhealthy so the next Exec restarts.
		c.unhealthy = true
	}
	return res, err
}

// restartLocked tears down the running subprocess (best effort) and
// starts a fresh one with the same configuration. The caller must hold
// startMu.
func (c *Client) restartLocked(ctx context.Context) error {
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
		_ = c.cmd.Wait()
	}
	c.cmd = nil
	c.stdin = nil
	c.stdout = nil
	c.stderrW = nil
	c.started = false
	c.unhealthy = false
	// Re-run Start without retaking the lock.
	return c.startLocked(ctx)
}

// execLocked is the unsynchronized core of Exec. The caller must hold
// startMu. We do not run multiple Exec concurrently; this lock both
// guards `started` and serializes I/O on stdin/stdout.
func (c *Client) execLocked(ctx context.Context, sql string) (*Result, error) {
	sentinel, err := newSentinel()
	if err != nil {
		return nil, err
	}
	// Trim trailing semicolons/whitespace then re-add a single ; before sentinel.
	body := strings.TrimRight(sql, "; \n\t\r")
	full := body + ";\nSELECT '" + sentinel + "' AS __sqld_sentinel__;\n"

	if _, err := io.WriteString(c.stdin, full); err != nil {
		return nil, fmt.Errorf("write to duckdb: %w", err)
	}

	// Read until we encounter a JSON array containing the sentinel.
	out, errOut, err := readUntilSentinel(ctx, c.stdout, c.stderrW, sentinel)
	if err != nil {
		return nil, err
	}
	if errOut != "" {
		return nil, fmt.Errorf("duckdb error: %s", strings.TrimSpace(errOut))
	}
	return parseResult(out)
}

// newSentinel returns a unique sentinel string that's safe inside a SQL
// single-quoted literal.
func newSentinel() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "__sqld_sentinel_" + hex.EncodeToString(b[:]) + "__", nil
}

// parseResult takes the JSON output preceding the sentinel result and
// decodes it into a Result. DuckDB -json mode emits one JSON array per
// statement; we want the last non-sentinel array.
func parseResult(blocks []string) (*Result, error) {
	if len(blocks) == 0 {
		return &Result{}, nil
	}
	// The sentinel SELECT produced the final array; everything before is
	// the user's last statement (or nothing, for non-SELECT statements).
	target := blocks[len(blocks)-1]
	var rows []map[string]any
	if err := json.Unmarshal([]byte(target), &rows); err != nil {
		return nil, fmt.Errorf("parse result json: %w", err)
	}
	if len(rows) == 0 {
		return &Result{}, nil
	}
	// Column order: DuckDB JSON preserves insertion order in newer Go json
	// libs only via json.Decoder + json.Number. Stdlib json.Unmarshal into
	// map drops order. To preserve column order we re-parse into a slice
	// of ordered key-value pairs.
	cols, ordered, err := parseOrderedRows(target)
	if err != nil {
		return nil, err
	}
	out := &Result{Columns: cols, Rows: make([][]any, len(ordered))}
	for i, row := range ordered {
		rowVals := make([]any, len(cols))
		for j, c := range cols {
			rowVals[j] = row[c]
		}
		out.Rows[i] = rowVals
	}
	return out, nil
}

// parseOrderedRows decodes a DuckDB -json array preserving column order
// from the first row's key insertion order.
func parseOrderedRows(s string) ([]string, []map[string]any, error) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, nil, fmt.Errorf("read array start: %w", err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '[' {
		return nil, nil, fmt.Errorf("expected array, got %v", tok)
	}
	var rows []map[string]any
	var cols []string
	for dec.More() {
		row, order, err := decodeOrderedObject(dec)
		if err != nil {
			return nil, nil, err
		}
		if cols == nil {
			cols = order
		}
		rows = append(rows, row)
	}
	return cols, rows, nil
}

func decodeOrderedObject(dec *json.Decoder) (map[string]any, []string, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, nil, fmt.Errorf("expected object, got %v", tok)
	}
	out := map[string]any{}
	var order []string
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, nil, fmt.Errorf("expected string key, got %v", keyTok)
		}
		order = append(order, key)
		var v any
		if err := dec.Decode(&v); err != nil {
			return nil, nil, fmt.Errorf("decode value for %q: %w", key, err)
		}
		out[key] = v
	}
	// consume closing }
	if _, err := dec.Token(); err != nil {
		return nil, nil, err
	}
	return out, order, nil
}
