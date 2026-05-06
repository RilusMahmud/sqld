package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/RilusMahmud/sqld/internal/discover"
	"github.com/RilusMahmud/sqld/internal/duck"
	"github.com/RilusMahmud/sqld/internal/history"
	"github.com/RilusMahmud/sqld/internal/render"
)

// Config wires the TUI to its collaborators. The embedding command is
// responsible for opening the duck.Client and history.Store; the TUI does
// not own their lifecycle.
type Config struct {
	Project   string
	Tables    []discover.Table
	ReadOnly  bool
	MaxRows   int
	Client    DuckClient
	History   *history.Store
	DuckDBVer string
}

// DuckClient is the subset of duck.Client that the TUI relies on.
// Defined as an interface so tests can stub it without spinning up a
// real subprocess.
type DuckClient interface {
	Exec(ctx context.Context, sql string) (*duck.Result, error)
	Cancel() error
}

// focusZone enumerates which pane currently receives key events.
type focusZone int

const (
	focusEditor focusZone = iota
	focusResults
	focusHistory
)

// Model is the top-level bubbletea model.
type Model struct {
	cfg    Config
	styles styles
	keys   keyMap
	width  int
	height int

	editor  editor
	results resultsPane
	history historyPane
	spinner spinner.Model

	focus focusZone

	running    bool
	cancelFn   context.CancelFunc
	queryStart time.Time

	showHelp bool

	exporting   bool
	exportInput textinput.Model
	exportMsg   string

	statusMsg     string
	statusExpires time.Time
}

// NewModel returns the top-level tea.Model. Call tea.NewProgram on it.
func NewModel(cfg Config) Model {
	if cfg.MaxRows <= 0 {
		cfg.MaxRows = 10000
	}
	sp := spinner.New()
	sp.Spinner = spinner.Dot

	exp := textinput.New()
	exp.Placeholder = "export filename (.csv)"
	exp.Prompt = "save: "

	m := Model{
		cfg:         cfg,
		styles:      newStyles(),
		keys:        newKeyMap(),
		editor:      newEditor(),
		results:     newResultsPane(cfg.MaxRows),
		history:     newHistoryPane(cfg.History, cfg.Project),
		spinner:     sp,
		focus:       focusEditor,
		exportInput: exp,
	}
	return m
}

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{
		m.editor.Focus(),
		m.history.Load(),
	}
	return tea.Batch(cmds...)
}

// queryDoneMsg is the result of a Client.Exec call dispatched on
// ctrl+space. err non-nil means the query (or the cancellation) failed.
type queryDoneMsg struct {
	res       *duck.Result
	err       error
	dur       time.Duration
	sql       string
	truncated bool
}

// exportDoneMsg is the outcome of a CSV export.
type exportDoneMsg struct {
	path string
	err  error
}

// statusFlashMsg sets a transient bottom-bar message.
type statusFlashMsg struct{ text string }

// statusClearMsg clears the flash if its expiry has passed.
type statusClearMsg struct{}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.layout()
		return m, nil

	case tea.KeyMsg:
		// Help overlay: any key dismisses unless inside an input.
		if m.showHelp {
			if k := msg.String(); k == "?" || k == "esc" || k == "q" {
				m.showHelp = false
			}
			return m, nil
		}
		// Export prompt overrides everything else.
		if m.exporting {
			return m.updateExporting(msg)
		}
		if handled, cmd := m.handleGlobalKey(msg); handled {
			return m, cmd
		}
		return m.routeKey(msg)

	case spinner.TickMsg:
		if m.running {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
		return m, nil

	case queryDoneMsg:
		var cmd tea.Cmd
		m, cmd = m.handleQueryDone(msg)
		return m, cmd

	case historyLoadedSelfMsg:
		var cmd tea.Cmd
		m.history, cmd, _ = m.history.Update(msg)
		return m, cmd

	case exportDoneMsg:
		if msg.err != nil {
			m.exportMsg = "export failed: " + msg.err.Error()
		} else {
			m.exportMsg = "exported → " + msg.path
		}
		return m, statusFlashCmd("export: " + m.exportMsg)

	case statusFlashMsg:
		m.statusMsg = msg.text
		m.statusExpires = time.Now().Add(3 * time.Second)
		return m, tea.Tick(3*time.Second, func(time.Time) tea.Msg { return statusClearMsg{} })

	case statusClearMsg:
		if time.Now().After(m.statusExpires) {
			m.statusMsg = ""
		}
		return m, nil
	}

	// Default: forward to the focused pane.
	return m.forwardToFocused(msg)
}

// handleGlobalKey processes keys that work regardless of pane focus.
// Returns handled=false if the key wasn't a global; in that case, the
// caller routes it to the focused pane. Handled keys must always set
// handled=true even when no tea.Cmd is produced — otherwise the same
// keystroke double-fires (typing `?` in the editor would toggle help
// AND insert `?` into the SQL buffer).
func (m *Model) handleGlobalKey(msg tea.KeyMsg) (handled bool, cmd tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		if m.running {
			if m.cancelFn != nil {
				m.cancelFn()
			}
			_ = m.cfg.Client.Cancel()
			return true, statusFlashCmd("cancelling…")
		}
		return true, tea.Quit
	case "?":
		m.showHelp = !m.showHelp
		return true, nil
	case "ctrl+space", "ctrl+@":
		return true, m.startQuery()
	case "tab":
		m.cycleFocus(+1)
		return true, nil
	case "shift+tab":
		m.cycleFocus(-1)
		return true, nil
	case "ctrl+l":
		m.results.Clear()
		return true, statusFlashCmd("results cleared")
	case "ctrl+k":
		m.editor.SetValue("")
		return true, nil
	case "ctrl+h":
		m.setFocus(focusHistory)
		return true, nil
	case "ctrl+r":
		m.setFocus(focusResults)
		return true, nil
	case "ctrl+e":
		if m.results.HasData() {
			m.exporting = true
			m.exportInput.SetValue(defaultExportName())
			return true, m.exportInput.Focus()
		}
		return true, statusFlashCmd("nothing to export")
	}
	return false, nil
}

// routeKey dispatches a key event to the focused pane after no global
// handler claimed it.
func (m Model) routeKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.focus {
	case focusEditor:
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(msg)
		return m, cmd
	case focusResults:
		var cmd tea.Cmd
		m.results, cmd = m.results.Update(msg)
		return m, cmd
	case focusHistory:
		// History pane has its own key handling (filter, nav, load, scope).
		if msg.String() == "ctrl+a" {
			return m, m.history.ToggleScope()
		}
		var cmd tea.Cmd
		var loaded string
		m.history, cmd, loaded = m.history.Update(msg)
		if loaded != "" {
			m.editor.SetValue(loaded)
			m.setFocus(focusEditor)
			return m, statusFlashCmd("loaded from history")
		}
		return m, cmd
	}
	return m, nil
}

func (m Model) forwardToFocused(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m.focus {
	case focusEditor:
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(msg)
		return m, cmd
	case focusResults:
		var cmd tea.Cmd
		m.results, cmd = m.results.Update(msg)
		return m, cmd
	case focusHistory:
		var cmd tea.Cmd
		m.history, cmd, _ = m.history.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) cycleFocus(d int) {
	zones := []focusZone{focusEditor, focusResults, focusHistory}
	idx := 0
	for i, z := range zones {
		if z == m.focus {
			idx = i
			break
		}
	}
	idx = (idx + d + len(zones)) % len(zones)
	m.setFocus(zones[idx])
}

func (m *Model) setFocus(z focusZone) {
	m.editor.Blur()
	m.results.Blur()
	m.history.Blur()
	m.focus = z
	switch z {
	case focusEditor:
		_ = m.editor.Focus()
	case focusResults:
		m.results.Focus()
	case focusHistory:
		m.history.Focus()
	}
}

// startQuery dispatches the editor buffer as a query. Read-only check
// runs synchronously; the actual Exec is a tea.Cmd so the UI stays alive.
func (m *Model) startQuery() tea.Cmd {
	if m.running {
		return statusFlashCmd("a query is already running — ctrl+c to cancel")
	}
	sql := strings.TrimSpace(m.editor.Value())
	if sql == "" {
		return statusFlashCmd("nothing to run")
	}
	if m.cfg.ReadOnly && duck.IsMutation(sql) {
		m.results.SetError(fmt.Errorf("mutating statements rejected (read-only mode)"), 0)
		return nil
	}
	m.running = true
	m.editor.SetLocked(true)
	m.results.MarkRunning(sql)
	m.queryStart = time.Now()

	ctx, cancel := context.WithCancel(context.Background())
	m.cancelFn = cancel

	client := m.cfg.Client
	cmds := []tea.Cmd{m.spinner.Tick, runQueryCmd(ctx, client, sql, m.queryStart)}
	return tea.Batch(cmds...)
}

// runQueryCmd executes sql and returns a queryDoneMsg.
func runQueryCmd(ctx context.Context, client DuckClient, sql string, start time.Time) tea.Cmd {
	return func() tea.Msg {
		res, err := client.Exec(ctx, sql)
		return queryDoneMsg{
			res: res, err: err, dur: time.Since(start), sql: sql,
		}
	}
}

func (m Model) handleQueryDone(msg queryDoneMsg) (Model, tea.Cmd) {
	m.running = false
	if m.cancelFn != nil {
		m.cancelFn()
		m.cancelFn = nil
	}
	m.editor.SetLocked(false)
	if m.focus == focusEditor {
		_ = m.editor.Focus()
	}
	if msg.err != nil {
		m.results.SetError(msg.err, msg.dur)
		m.recordHistory(msg.sql, msg.dur, nil, msg.err)
		return m, m.history.Load()
	}
	res := msg.res
	truncated := false
	if res != nil && m.cfg.MaxRows > 0 && len(res.Rows) > m.cfg.MaxRows {
		res = &duck.Result{
			Columns: res.Columns,
			Rows:    res.Rows[:m.cfg.MaxRows],
		}
		truncated = true
	}
	m.results.SetResult(res, msg.dur, truncated)
	m.recordHistory(msg.sql, msg.dur, res, nil)
	return m, m.history.Load()
}

func (m *Model) recordHistory(sql string, dur time.Duration, res *duck.Result, execErr error) {
	if m.cfg.History == nil {
		return
	}
	abs, _ := filepath.Abs(m.cfg.Project)
	entry := history.Entry{
		Project:    abs,
		SQL:        sql,
		DurationMs: dur.Milliseconds(),
		Rows:       -1,
	}
	if execErr != nil {
		entry.Error = execErr.Error()
	} else if res != nil {
		entry.Rows = int64(len(res.Rows))
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := m.cfg.History.Add(ctx, entry); err != nil {
		// Non-fatal — surface to status bar via flash.
		m.statusMsg = "history write failed: " + err.Error()
	}
}

func (m Model) updateExporting(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.exporting = false
		m.exportInput.Blur()
		return m, nil
	case "enter":
		path := strings.TrimSpace(m.exportInput.Value())
		m.exporting = false
		m.exportInput.Blur()
		if path == "" {
			path = defaultExportName()
		}
		return m, exportCmd(path, m.results.Result())
	}
	var cmd tea.Cmd
	m.exportInput, cmd = m.exportInput.Update(msg)
	return m, cmd
}

func exportCmd(path string, res *duck.Result) tea.Cmd {
	return func() tea.Msg {
		if res == nil {
			return exportDoneMsg{path: path, err: fmt.Errorf("no results to export")}
		}
		f, err := os.Create(path)
		if err != nil {
			return exportDoneMsg{path: path, err: err}
		}
		defer f.Close()
		if err := render.CSV(f, res, ','); err != nil {
			return exportDoneMsg{path: path, err: err}
		}
		return exportDoneMsg{path: path}
	}
}

func defaultExportName() string {
	return fmt.Sprintf("sqld-export-%s.csv", time.Now().Format("20060102-150405"))
}

func statusFlashCmd(text string) tea.Cmd {
	return func() tea.Msg { return statusFlashMsg{text: text} }
}

// layout sizes the panes based on the terminal dimensions.
func (m *Model) layout() {
	if m.width < 20 || m.height < 10 {
		return
	}
	innerW := m.width - 4
	editorH := 8
	historyH := 6
	resultsH := m.height - editorH - historyH - 6 // borders + status
	if resultsH < 4 {
		resultsH = 4
	}
	m.editor.SetSize(innerW-2, editorH-2)
	m.results.SetSize(innerW-2, resultsH-2)
	m.history.SetSize(innerW-2, historyH-2)
}

// View renders the full UI. Help overlay and export prompt take precedence.
func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "starting…"
	}
	if m.showHelp {
		return m.renderHelp()
	}

	var b strings.Builder
	b.WriteString(m.styles.header.Render(m.headerText()))
	b.WriteByte('\n')
	b.WriteString(m.paneStyle(focusEditor).Render(m.editor.View()))
	b.WriteByte('\n')
	b.WriteString(m.paneStyle(focusResults).Render(m.results.View(m.styles)))
	b.WriteByte('\n')
	b.WriteString(m.paneStyle(focusHistory).Render(m.history.View(m.styles)))
	b.WriteByte('\n')
	b.WriteString(m.statusBar())
	if m.exporting {
		b.WriteString("\n")
		b.WriteString(m.exportInput.View())
	}
	return b.String()
}

func (m Model) headerText() string {
	rel := m.cfg.Project
	if r, err := filepath.Rel(".", m.cfg.Project); err == nil && !strings.HasPrefix(r, "..") {
		rel = r
	}
	return fmt.Sprintf("sqld · %s · %d table%s · duckdb %s",
		rel, len(m.cfg.Tables), pluralS(len(m.cfg.Tables)), m.cfg.DuckDBVer)
}

func (m Model) paneStyle(z focusZone) lipgloss.Style {
	if z == m.focus {
		return m.styles.paneActive.Width(m.width - 2)
	}
	return m.styles.pane.Width(m.width - 2)
}

func (m Model) statusBar() string {
	parts := []string{
		fmt.Sprintf("[ctrl+space] run · [ctrl+c] cancel · [tab] focus · [?] help"),
	}
	if m.running {
		parts = append(parts, m.spinner.View()+" running…")
	} else if m.statusMsg != "" {
		parts = append(parts, m.statusMsg)
	} else {
		parts = append(parts, m.results.statusBar())
	}
	return m.styles.statusBar.Render(strings.Join(parts, "  ·  "))
}

func (m Model) renderHelp() string {
	var b strings.Builder
	b.WriteString(m.styles.header.Render("sqld · key bindings"))
	b.WriteString("\n\n")
	for _, line := range m.keys.helpLines() {
		b.WriteString(fmt.Sprintf("  %-32s %s\n", line[0], line[1]))
	}
	b.WriteString("\n")
	b.WriteString(m.styles.dim.Render("(press ? or esc to close)"))
	return m.styles.pane.Width(m.width - 2).Render(b.String())
}
