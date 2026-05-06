package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/RilusMahmud/sqld/internal/history"
)

// historyPane renders a scrollable list of past queries with optional
// substring filter and per-project / all-projects toggle.
type historyPane struct {
	store       *history.Store
	project     string
	allProjects bool
	entries     []history.Entry
	filtered    []int // indices into entries that match the current filter
	cursor      int   // index into filtered
	width       int
	height      int
	focused     bool
	filtering   bool
	filterInput textinput.Model
}

func newHistoryPane(store *history.Store, project string) historyPane {
	ti := textinput.New()
	ti.Placeholder = "filter…"
	ti.Prompt = "/ "
	ti.CharLimit = 256
	return historyPane{
		store:       store,
		project:     project,
		filterInput: ti,
	}
}

// historyLoadedMsg is emitted by Load(); the model swaps in the entries.
type historyLoadedMsg struct {
	entries []history.Entry
	err     error
}

// historyLoadedSelfMsg is the variant produced by the pane's own Load
// command (used during refresh after a successful query).
type historyLoadedSelfMsg historyLoadedMsg

// historyLoadCmd reads from the store. project="" → all projects.
func historyLoadCmd(store *history.Store, project string) tea.Cmd {
	if store == nil {
		return func() tea.Msg { return historyLoadedSelfMsg{} }
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		entries, err := store.List(ctx, project, 1000)
		return historyLoadedSelfMsg{entries: entries, err: err}
	}
}

// Load returns the bubbletea command to load (or reload) entries.
func (h *historyPane) Load() tea.Cmd {
	scope := h.project
	if h.allProjects {
		scope = ""
	}
	return historyLoadCmd(h.store, scope)
}

// SetEntries replaces the current entries (called after a load message).
func (h *historyPane) SetEntries(entries []history.Entry) {
	h.entries = entries
	h.applyFilter()
	if h.cursor >= len(h.filtered) {
		h.cursor = 0
	}
}

func (h *historyPane) Focus() { h.focused = true }
func (h *historyPane) Blur() {
	h.focused = false
	h.filtering = false
	h.filterInput.Blur()
}

// SetSize sets the viewport.
func (h *historyPane) SetSize(w, height int) {
	h.width = w
	h.height = height
}

// Selected returns the SQL of the currently highlighted entry, or "".
func (h *historyPane) Selected() string {
	if len(h.filtered) == 0 {
		return ""
	}
	if h.cursor >= len(h.filtered) {
		return ""
	}
	return h.entries[h.filtered[h.cursor]].SQL
}

// ToggleScope flips between current-project and all-projects.
func (h *historyPane) ToggleScope() tea.Cmd {
	h.allProjects = !h.allProjects
	return h.Load()
}

func (h *historyPane) applyFilter() {
	q := strings.TrimSpace(h.filterInput.Value())
	h.filtered = h.filtered[:0]
	for i, e := range h.entries {
		if q == "" || strings.Contains(strings.ToLower(e.SQL), strings.ToLower(q)) {
			h.filtered = append(h.filtered, i)
		}
	}
}

func (h *historyPane) Update(msg tea.Msg) (historyPane, tea.Cmd, string) {
	// The third return value is "load this SQL into editor" when non-empty.
	var cmd tea.Cmd
	switch m := msg.(type) {
	case historyLoadedSelfMsg:
		if m.err == nil {
			h.SetEntries(m.entries)
		}
		return *h, nil, ""
	case tea.KeyMsg:
		if h.filtering {
			switch m.String() {
			case "esc":
				h.filtering = false
				h.filterInput.Blur()
				h.filterInput.SetValue("")
				h.applyFilter()
				return *h, nil, ""
			case "enter":
				h.filtering = false
				h.filterInput.Blur()
				return *h, nil, ""
			}
			h.filterInput, cmd = h.filterInput.Update(msg)
			h.applyFilter()
			if h.cursor >= len(h.filtered) {
				h.cursor = 0
			}
			return *h, cmd, ""
		}
		switch m.String() {
		case "up", "k":
			if h.cursor > 0 {
				h.cursor--
			}
		case "down", "j":
			if h.cursor < len(h.filtered)-1 {
				h.cursor++
			}
		case "/":
			h.filtering = true
			h.filterInput.SetValue("")
			return *h, h.filterInput.Focus(), ""
		case "enter":
			return *h, nil, h.Selected()
		}
	}
	return *h, nil, ""
}

// View renders the pane interior.
func (h *historyPane) View(s styles) string {
	var b strings.Builder
	hdr := "History"
	if h.allProjects {
		hdr += " · all projects"
	} else {
		hdr += " · current project"
	}
	if h.store == nil {
		hdr += " · disabled (--no-history)"
	}
	b.WriteString(s.dim.Render(hdr))
	b.WriteByte('\n')
	if h.filtering || h.filterInput.Value() != "" {
		b.WriteString(h.filterInput.View())
		b.WriteByte('\n')
	}
	if h.store == nil {
		return b.String()
	}
	if len(h.filtered) == 0 {
		b.WriteString(s.dim.Render("(no entries)"))
		return b.String()
	}
	maxLines := h.height - 3
	if maxLines < 1 {
		maxLines = 1
	}
	// Window around cursor.
	start := 0
	if h.cursor >= maxLines {
		start = h.cursor - maxLines + 1
	}
	end := start + maxLines
	if end > len(h.filtered) {
		end = len(h.filtered)
	}
	for i := start; i < end; i++ {
		e := h.entries[h.filtered[i]]
		ts := e.TS.Local().Format("15:04")
		line := fmt.Sprintf("%s  %s", ts, oneLine(e.SQL))
		if i == h.cursor && h.focused {
			b.WriteString(s.highlight.Render("▸ " + line))
		} else {
			b.WriteString("  " + line)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// oneLine collapses multi-line SQL into a single short preview.
func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 80 {
		s = s[:77] + "..."
	}
	return s
}
