package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/RilusMahmud/sqld/internal/duck"
)

// resultsState is the pane's mode: empty, running, or showing data/error.
type resultsState int

const (
	resultsIdle resultsState = iota
	resultsRunning
	resultsData
	resultsError
)

// resultsPane shows the latest query result, an inline error, or a
// "running" notice. Width/height are set by the parent on resize.
type resultsPane struct {
	state     resultsState
	tbl       table.Model
	last      *duck.Result
	lastSQL   string
	dur       time.Duration
	errMsg    string
	truncated bool
	maxRows   int
	width     int
	height    int
	focused   bool
	statusLn  string // pre-rendered status line (e.g. "4 rows · 23ms")
}

func newResultsPane(maxRows int) resultsPane {
	t := table.New(
		table.WithFocused(false),
		table.WithHeight(8),
	)
	return resultsPane{state: resultsIdle, tbl: t, maxRows: maxRows}
}

func (r *resultsPane) Focus() { r.focused = true; r.tbl.Focus() }
func (r *resultsPane) Blur()  { r.focused = false; r.tbl.Blur() }
func (r *resultsPane) Clear() { *r = newResultsPane(r.maxRows); r.SetSize(r.width, r.height) }

func (r *resultsPane) HasData() bool { return r.state == resultsData && r.last != nil }
func (r *resultsPane) Result() *duck.Result {
	if r.last == nil {
		return nil
	}
	return r.last
}

func (r *resultsPane) MarkRunning(sql string) {
	r.state = resultsRunning
	r.lastSQL = sql
	r.errMsg = ""
	r.statusLn = "running…"
}

// SetResult stores a successful result and rebuilds the table view.
func (r *resultsPane) SetResult(res *duck.Result, dur time.Duration, truncated bool) {
	r.state = resultsData
	r.last = res
	r.dur = dur
	r.truncated = truncated
	r.errMsg = ""
	r.rebuildTable()
	suffix := ""
	if truncated {
		suffix = fmt.Sprintf(" · capped at %d", r.maxRows)
	}
	r.statusLn = fmt.Sprintf("%d row%s · %dms%s",
		len(res.Rows), pluralS(len(res.Rows)), dur.Milliseconds(), suffix)
}

func (r *resultsPane) SetError(err error, dur time.Duration) {
	r.state = resultsError
	r.errMsg = err.Error()
	r.dur = dur
	r.statusLn = fmt.Sprintf("error · %dms", dur.Milliseconds())
}

func (r *resultsPane) SetSize(w, h int) {
	r.width = w
	r.height = h
	if h < 4 {
		h = 4
	}
	r.tbl.SetHeight(h - 2)
	r.tbl.SetWidth(w)
	if r.HasData() {
		r.rebuildTable()
	}
}

// rebuildTable computes column widths and rebuilds the bubbles/table model.
func (r *resultsPane) rebuildTable() {
	if r.last == nil || len(r.last.Columns) == 0 {
		return
	}
	cols := make([]table.Column, len(r.last.Columns))
	widths := make([]int, len(r.last.Columns))
	for i, c := range r.last.Columns {
		widths[i] = len(c)
	}
	// Sample widths from the first 100 rows.
	sampleN := len(r.last.Rows)
	if sampleN > 100 {
		sampleN = 100
	}
	for i := 0; i < sampleN; i++ {
		row := r.last.Rows[i]
		for j, v := range row {
			s := formatCell(v)
			if len(s) > widths[j] {
				widths[j] = len(s)
			}
		}
	}
	for i, c := range r.last.Columns {
		w := widths[i]
		if w < 4 {
			w = 4
		}
		if w > 60 {
			w = 60
		}
		cols[i] = table.Column{Title: c, Width: w}
	}
	rows := make([]table.Row, len(r.last.Rows))
	for i, row := range r.last.Rows {
		rr := make(table.Row, len(row))
		for j, v := range row {
			rr[j] = truncate(formatCell(v), 60)
		}
		rows[i] = rr
	}
	r.tbl.SetColumns(cols)
	r.tbl.SetRows(rows)
}

func (r *resultsPane) Update(msg tea.Msg) (resultsPane, tea.Cmd) {
	if r.state != resultsData {
		return *r, nil
	}
	var cmd tea.Cmd
	r.tbl, cmd = r.tbl.Update(msg)
	return *r, cmd
}

// View renders the pane interior. The parent wraps it in a border.
func (r *resultsPane) View(s styles) string {
	header := s.dim.Render("Results · " + r.statusLn)
	switch r.state {
	case resultsIdle:
		return header + "\n\n" + s.dim.Render("(no query yet — type SQL above and press ctrl+space)")
	case resultsRunning:
		return header + "\n\n" + s.highlight.Render("running query…")
	case resultsError:
		return header + "\n\n" + s.error.Render("Error") + "\n  " + r.errMsg
	case resultsData:
		if r.last == nil || len(r.last.Columns) == 0 {
			return header + "\n\n" + s.dim.Render("(no rows)")
		}
		return header + "\n" + r.tbl.View()
	}
	return header
}

// formatCell mirrors render.formatCell so the TUI doesn't depend on the
// render package's private behavior.
func formatCell(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case json.Number:
		return string(x)
	case string:
		return x
	case []byte:
		return fmt.Sprintf("<blob:%d bytes>", len(x))
	case bool:
		if x {
			return "true"
		}
		return "false"
	case map[string]any, []any:
		b, _ := json.Marshal(x)
		s := string(b)
		if len(s) > 80 {
			s = s[:77] + "..."
		}
		return s
	default:
		return fmt.Sprintf("%v", x)
	}
}

func truncate(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	if max <= 1 {
		return "…"
	}
	return s[:max-1] + "…"
}

func pluralS(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// statusBarFor returns the one-line summary for the bottom status bar
// when the results pane is the active source of state.
func (r *resultsPane) statusBar() string {
	if r.state == resultsRunning {
		return "running"
	}
	if r.statusLn == "" {
		return "idle"
	}
	return r.statusLn
}

// strings.Builder helper — kept private to allow future enhancements.
var _ = strings.Builder{}
