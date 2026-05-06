package tui

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/RilusMahmud/sqld/internal/duck"
)

// fakeClient implements DuckClient with a programmable response. Each
// call records what it saw so tests can assert on dispatch.
type fakeClient struct {
	res         *duck.Result
	err         error
	delay       time.Duration
	calls       int
	cancelled   bool
	gotCtx      context.Context
	gotSQL      string
	cancelCalls int
}

func (f *fakeClient) Exec(ctx context.Context, sql string) (*duck.Result, error) {
	f.calls++
	f.gotCtx = ctx
	f.gotSQL = sql
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			f.cancelled = true
			return nil, ctx.Err()
		}
	}
	return f.res, f.err
}

func (f *fakeClient) Cancel() error {
	f.cancelCalls++
	return nil
}

func keyMsg(s string) tea.KeyMsg {
	switch s {
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		return tea.KeyMsg{Type: tea.KeyShiftTab}
	case "ctrl+space":
		return tea.KeyMsg{Type: tea.KeyCtrlAt}
	case "ctrl+l":
		return tea.KeyMsg{Type: tea.KeyCtrlL}
	case "ctrl+k":
		return tea.KeyMsg{Type: tea.KeyCtrlK}
	case "ctrl+h":
		return tea.KeyMsg{Type: tea.KeyCtrlH}
	case "ctrl+s":
		return tea.KeyMsg{Type: tea.KeyCtrlS}
	case "ctrl+r":
		return tea.KeyMsg{Type: tea.KeyCtrlR}
	case "ctrl+c":
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	case "ctrl+e":
		return tea.KeyMsg{Type: tea.KeyCtrlE}
	case "?":
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestFocusRotation(t *testing.T) {
	fc := &fakeClient{}
	m := NewModel(Config{Project: "/tmp", Client: fc, MaxRows: 1000})
	m.width, m.height = 100, 40
	m.layout()

	if m.focus != focusEditor {
		t.Errorf("initial focus = %v, want focusEditor", m.focus)
	}
	mi, _ := m.Update(keyMsg("tab"))
	m = mi.(Model)
	if m.focus != focusResults {
		t.Errorf("after tab: %v, want focusResults", m.focus)
	}
	mi, _ = m.Update(keyMsg("tab"))
	m = mi.(Model)
	if m.focus != focusHistory {
		t.Errorf("after tab tab: %v, want focusHistory", m.focus)
	}
	mi, _ = m.Update(keyMsg("shift+tab"))
	m = mi.(Model)
	if m.focus != focusResults {
		t.Errorf("after shift+tab: %v, want focusResults", m.focus)
	}
}

func TestQueryDispatchAndRecord(t *testing.T) {
	fc := &fakeClient{
		res: &duck.Result{Columns: []string{"x"}, Rows: [][]any{{int64(1)}}},
	}
	m := NewModel(Config{Project: "/tmp", Client: fc, MaxRows: 1000, ReadOnly: true})
	m.width, m.height = 100, 40
	m.layout()
	m.editor.SetValue("SELECT 1")

	mi, cmd := m.Update(keyMsg("ctrl+space"))
	m = mi.(Model)
	if !m.running {
		t.Fatalf("running should be true after dispatch")
	}
	if cmd == nil {
		t.Fatalf("dispatch should produce a tea.Cmd")
	}
	// Drain commands until we see the queryDoneMsg.
	msg := drainForResult(cmd)
	if fc.calls != 1 {
		t.Errorf("Exec called %d times, want 1", fc.calls)
	}
	if fc.gotSQL != "SELECT 1" {
		t.Errorf("got SQL %q, want %q", fc.gotSQL, "SELECT 1")
	}
	mi, _ = m.Update(msg)
	m = mi.(Model)
	if m.running {
		t.Errorf("running should be false after queryDoneMsg")
	}
	if !m.results.HasData() {
		t.Errorf("results should hold data after success")
	}
}

func TestReadOnlyRejectsMutation(t *testing.T) {
	fc := &fakeClient{}
	m := NewModel(Config{Project: "/tmp", Client: fc, MaxRows: 1000, ReadOnly: true})
	m.width, m.height = 100, 40
	m.layout()
	m.editor.SetValue("DELETE FROM users")

	mi, _ := m.Update(keyMsg("ctrl+space"))
	m = mi.(Model)
	if fc.calls != 0 {
		t.Errorf("Exec should not be called for mutating SQL in read-only mode")
	}
	if m.results.state != resultsError {
		t.Errorf("results state = %v, want resultsError", m.results.state)
	}
}

func TestCtrlCQuitsWhenIdle(t *testing.T) {
	fc := &fakeClient{}
	m := NewModel(Config{Project: "/tmp", Client: fc, MaxRows: 1000})
	m.width, m.height = 100, 40
	m.layout()

	_, cmd := m.Update(keyMsg("ctrl+c"))
	if cmd == nil {
		t.Fatalf("ctrl+c idle should return tea.Quit cmd")
	}
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); !ok {
		t.Errorf("ctrl+c idle: cmd returned %T, want tea.QuitMsg", msg)
	}
}

func TestCtrlCCancelsRunningQuery(t *testing.T) {
	fc := &fakeClient{
		res:   &duck.Result{Columns: []string{"x"}, Rows: [][]any{{int64(1)}}},
		delay: 200 * time.Millisecond,
	}
	m := NewModel(Config{Project: "/tmp", Client: fc, MaxRows: 1000})
	m.width, m.height = 100, 40
	m.layout()
	m.editor.SetValue("SELECT 1")

	mi, _ := m.Update(keyMsg("ctrl+space"))
	m = mi.(Model)
	if !m.running {
		t.Fatalf("expected running")
	}
	mi, _ = m.Update(keyMsg("ctrl+c"))
	m = mi.(Model)
	if fc.cancelCalls != 1 {
		t.Errorf("Cancel called %d times, want 1", fc.cancelCalls)
	}
	if !m.running {
		t.Errorf("query should still be marked running until queryDoneMsg arrives")
	}
}

func TestClearEditor(t *testing.T) {
	fc := &fakeClient{}
	m := NewModel(Config{Project: "/tmp", Client: fc, MaxRows: 1000})
	m.width, m.height = 100, 40
	m.layout()
	m.editor.SetValue("SELECT garbage")
	mi, _ := m.Update(keyMsg("ctrl+k"))
	m = mi.(Model)
	if got := m.editor.Value(); got != "" {
		t.Errorf("editor not cleared: %q", got)
	}
}

func TestExportRequiresData(t *testing.T) {
	fc := &fakeClient{}
	m := NewModel(Config{Project: "/tmp", Client: fc, MaxRows: 1000})
	m.width, m.height = 100, 40
	m.layout()
	mi, _ := m.Update(keyMsg("ctrl+e"))
	m = mi.(Model)
	if m.exporting {
		t.Errorf("export prompt opened with no data")
	}
}

// TestGlobalKeyDoesNotDoubleFire guards against a regression where
// state-mutating global keys also got routed to the focused pane,
// inserting `?` into the editor or applying ctrl+k twice. Drives keys
// that previously double-fired and asserts the editor buffer is intact.
func TestGlobalKeyDoesNotDoubleFire(t *testing.T) {
	fc := &fakeClient{}
	m := NewModel(Config{Project: "/tmp", Client: fc, MaxRows: 1000})
	m.width, m.height = 100, 40
	m.layout()

	mi, _ := m.Update(keyMsg("?"))
	m = mi.(Model)
	if !m.showHelp {
		t.Errorf("? should toggle help on")
	}
	if got := m.editor.Value(); got != "" {
		t.Errorf("editor mutated by ? key: %q", got)
	}
	// Dismiss help; cycle focus; ensure editor still empty.
	mi, _ = m.Update(keyMsg("?"))
	m = mi.(Model)
	mi, _ = m.Update(keyMsg("tab"))
	m = mi.(Model)
	if m.focus != focusResults {
		t.Errorf("focus = %v, want focusResults", m.focus)
	}
	mi, _ = m.Update(keyMsg("tab"))
	m = mi.(Model)
	if m.focus != focusHistory {
		t.Errorf("focus = %v after second tab, want focusHistory", m.focus)
	}
	if got := m.editor.Value(); got != "" {
		t.Errorf("editor mutated by focus cycle: %q", got)
	}
}

func TestQueryError(t *testing.T) {
	fc := &fakeClient{err: errors.New("Catalog Error: bad table")}
	m := NewModel(Config{Project: "/tmp", Client: fc, MaxRows: 1000})
	m.width, m.height = 100, 40
	m.layout()
	m.editor.SetValue("SELECT * FROM nope")

	mi, cmd := m.Update(keyMsg("ctrl+space"))
	m = mi.(Model)
	msg := drainForResult(cmd)
	mi, _ = m.Update(msg)
	m = mi.(Model)
	if m.results.state != resultsError {
		t.Errorf("expected resultsError, got %v", m.results.state)
	}
}

// drainForResult walks a tea.Cmd batch and returns the first queryDoneMsg
// it produces. Any other messages are ignored.
func drainForResult(cmd tea.Cmd) tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			if got := drainForResult(c); got != nil {
				if _, ok := got.(queryDoneMsg); ok {
					return got
				}
			}
		}
		return nil
	}
	if _, ok := msg.(queryDoneMsg); ok {
		return msg
	}
	return msg
}
