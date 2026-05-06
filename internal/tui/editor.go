package tui

import (
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
)

// editor wraps a bubbles textarea for multi-line SQL input.
//
// Most terminals don't send a distinct ctrl+enter; sqld binds run to
// ctrl+space (key code "ctrl+@"). Submission is detected by the parent
// model so the editor itself never short-circuits Update.
type editor struct {
	ta      textarea.Model
	focused bool
	locked  bool
}

func newEditor() editor {
	ta := textarea.New()
	ta.Placeholder = "SELECT 1; -- ctrl+space to run · ctrl+k to clear"
	ta.Prompt = "▸ "
	ta.ShowLineNumbers = false
	ta.CharLimit = 0
	ta.SetWidth(80)
	ta.SetHeight(8)
	return editor{ta: ta}
}

// Value returns the current SQL buffer.
func (e *editor) Value() string { return e.ta.Value() }

// SetValue replaces the buffer (used by history "load" / clear).
func (e *editor) SetValue(s string) { e.ta.SetValue(s) }

// SetSize lays out the editor for the given pane interior.
func (e *editor) SetSize(w, h int) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	e.ta.SetWidth(w)
	e.ta.SetHeight(h)
}

// Focus / Blur drive both the textarea cursor and the editor's pane
// border. Focus is no-op while locked (running query).
func (e *editor) Focus() tea.Cmd {
	e.focused = true
	if e.locked {
		return nil
	}
	return e.ta.Focus()
}

func (e *editor) Blur() {
	e.focused = false
	e.ta.Blur()
}

func (e *editor) SetLocked(locked bool) {
	e.locked = locked
	if locked {
		e.ta.Blur()
	} else if e.focused {
		_ = e.ta.Focus()
	}
}

func (e *editor) Update(msg tea.Msg) (editor, tea.Cmd) {
	if e.locked {
		return *e, nil
	}
	var cmd tea.Cmd
	e.ta, cmd = e.ta.Update(msg)
	return *e, cmd
}

func (e *editor) View() string {
	return e.ta.View()
}
