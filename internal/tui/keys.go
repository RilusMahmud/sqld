package tui

import "github.com/charmbracelet/bubbles/key"

// keyMap centralizes the key bindings declared in SPEC.md so the help
// overlay and Update routing pull from one source.
type keyMap struct {
	Run        key.Binding
	Cancel     key.Binding
	ClearOut   key.Binding
	ClearEdit  key.Binding
	FocusHist  key.Binding
	FocusEdit  key.Binding
	FocusRes   key.Binding
	NextPane   key.Binding
	PrevPane   key.Binding
	HistFilter key.Binding
	HistToggle key.Binding
	Export     key.Binding
	Help       key.Binding
	Quit       key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		Run:        key.NewBinding(key.WithKeys("ctrl+@"), key.WithHelp("ctrl+enter", "run query")),
		Cancel:     key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "cancel / quit")),
		ClearOut:   key.NewBinding(key.WithKeys("ctrl+l"), key.WithHelp("ctrl+l", "clear results")),
		ClearEdit:  key.NewBinding(key.WithKeys("ctrl+k"), key.WithHelp("ctrl+k", "clear editor")),
		FocusHist:  key.NewBinding(key.WithKeys("ctrl+h"), key.WithHelp("ctrl+h", "focus history")),
		FocusEdit:  key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("ctrl+s", "focus editor")),
		FocusRes:   key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "focus results")),
		NextPane:   key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next pane")),
		PrevPane:   key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "prev pane")),
		HistFilter: key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter history")),
		HistToggle: key.NewBinding(key.WithKeys("ctrl+a"), key.WithHelp("ctrl+a", "all-projects toggle")),
		Export:     key.NewBinding(key.WithKeys("ctrl+e"), key.WithHelp("ctrl+e", "export results to CSV")),
		Help:       key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Quit:       key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit (history pane only)")),
	}
}

// helpLines flattens the keymap into rows of {keys, description} for the
// help overlay.
func (k keyMap) helpLines() [][2]string {
	return [][2]string{
		{"ctrl+enter / ctrl+space", "Run query"},
		{"ctrl+c", "Cancel running query (or quit if idle)"},
		{"tab / shift+tab", "Cycle pane focus"},
		{"ctrl+l", "Clear results pane"},
		{"ctrl+k", "Clear SQL editor"},
		{"ctrl+h", "Focus history pane"},
		{"ctrl+e", "Export results to CSV"},
		{"↑/↓ (history)", "Navigate entries"},
		{"enter (history)", "Load entry into editor"},
		{"/ (history)", "Filter history"},
		{"ctrl+a (history)", "Toggle all-projects vs current project"},
		{"?", "Toggle this help"},
	}
}
