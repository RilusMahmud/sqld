//go:build integration

package tui

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/RilusMahmud/sqld/internal/discover"
	"github.com/RilusMahmud/sqld/internal/duck"
)

// TestTUIWithRealDuckDB drives the live TUI model end-to-end against a
// real DuckDB subprocess. It does not render to a terminal — what it
// verifies is the message/state pipeline: query dispatch, result
// hydration into the table, history recording, and View() not panicking.
func TestTUIWithRealDuckDB(t *testing.T) {
	if _, err := exec.LookPath("duckdb"); err != nil {
		t.Skip("duckdb not on PATH; skipping live TUI integration test")
	}

	walk, err := discover.Walk("../../testdata/sample", discover.DefaultOptions())
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	if len(walk.Tables) == 0 {
		t.Fatalf("no tables discovered under testdata/sample")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client := duck.NewClient(duck.ClientConfig{
		StartupSQL: duck.ViewSQL(walk.Tables),
	})
	if err := client.Start(ctx); err != nil {
		t.Fatalf("start client: %v", err)
	}
	defer client.Close()

	m := NewModel(Config{
		Project:   walk.Root,
		Tables:    walk.Tables,
		ReadOnly:  true,
		MaxRows:   1000,
		Client:    client,
		DuckDBVer: client.Version().String(),
	})
	m.width, m.height = 120, 40
	m.layout()

	// Type a query and submit.
	m.editor.SetValue("SELECT count(*) AS n FROM users")
	mi, cmd := m.Update(keyMsg("ctrl+space"))
	m = mi.(Model)
	if !m.running {
		t.Fatalf("expected running=true after ctrl+space")
	}
	msg := drainForResult(cmd)
	mi, _ = m.Update(msg)
	m = mi.(Model)

	if m.running {
		t.Errorf("running should be false after queryDoneMsg")
	}
	if !m.results.HasData() {
		t.Errorf("results should hold data")
	}
	res := m.results.Result()
	if res == nil || len(res.Rows) != 1 {
		t.Fatalf("expected 1 row, got %v", res)
	}
	view := m.View()
	if !strings.Contains(view, "sqld") {
		t.Errorf("View() missing header chrome:\n%s", view)
	}
	if !strings.Contains(view, "Results") {
		t.Errorf("View() missing results pane:\n%s", view)
	}
}

// TestTUIBadQueryRendersError exercises the error path: a syntactically
// valid but semantically broken query should land in resultsError state
// and View() should mention "Error".
func TestTUIBadQueryRendersError(t *testing.T) {
	if _, err := exec.LookPath("duckdb"); err != nil {
		t.Skip("duckdb not on PATH; skipping live TUI integration test")
	}
	walk, err := discover.Walk("../../testdata/sample", discover.DefaultOptions())
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := duck.NewClient(duck.ClientConfig{StartupSQL: duck.ViewSQL(walk.Tables)})
	if err := client.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer client.Close()

	m := NewModel(Config{Project: walk.Root, Tables: walk.Tables, Client: client, MaxRows: 100, ReadOnly: true, DuckDBVer: client.Version().String()})
	m.width, m.height = 120, 40
	m.layout()
	m.editor.SetValue("SELECT * FROM nonexistent_table_xyz")

	mi, cmd := m.Update(keyMsg("ctrl+space"))
	m = mi.(Model)
	msg := drainForResult(cmd)
	mi, _ = m.Update(msg)
	m = mi.(Model)

	if m.results.state != resultsError {
		t.Errorf("expected resultsError, got %v (msg=%q)", m.results.state, m.results.errMsg)
	}
	if !strings.Contains(strings.ToLower(m.results.errMsg), "nonexistent_table_xyz") {
		t.Errorf("expected error to mention table name, got %q", m.results.errMsg)
	}
	view := m.View()
	if !strings.Contains(view, "Error") {
		t.Errorf("View() should render Error label:\n%s", view)
	}
}

// TestTUIClientCancelMarksUnhealthy verifies that the client-side
// recovery path works: after a cancellation, the next Exec restarts the
// subprocess transparently and runs the next query successfully.
func TestTUIClientCancelMarksUnhealthy(t *testing.T) {
	if _, err := exec.LookPath("duckdb"); err != nil {
		t.Skip("duckdb not on PATH; skipping live cancel test")
	}
	walk, err := discover.Walk("../../testdata/sample", discover.DefaultOptions())
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client := duck.NewClient(duck.ClientConfig{StartupSQL: duck.ViewSQL(walk.Tables)})
	if err := client.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer client.Close()

	// Cancel a long-running query mid-flight.
	cctx, ccancel := context.WithTimeout(ctx, 50*time.Millisecond)
	_, err = client.Exec(cctx, "SELECT count(*) FROM range(1, 100000000) r1, range(1, 200) r2")
	ccancel()
	if err == nil {
		// Some hardware finishes that query in <50ms; not a real failure.
		t.Skip("cancel race: query finished before timeout")
	}

	// Next Exec should auto-restart and succeed.
	res, err := client.Exec(ctx, "SELECT count(*) AS n FROM users")
	if err != nil {
		t.Fatalf("post-cancel exec failed: %v", err)
	}
	if len(res.Rows) != 1 {
		t.Errorf("expected 1 row, got %d", len(res.Rows))
	}
}

var _ = tea.KeyMsg{} // keep tea import live for keyMsg helper symmetry
