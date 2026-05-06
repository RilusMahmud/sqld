// Package tui implements the bubbletea-based terminal UI: SQL editor,
// results table, and query history. Each pane lives in its own file and
// implements tea.Model; the top-level Model in model.go orchestrates focus
// and dispatches queries to the duck.Client.
package tui

import "github.com/charmbracelet/lipgloss"

// styles holds lipgloss styles used across panes. NO_COLOR is honored
// implicitly: lipgloss respects the env var.
type styles struct {
	header     lipgloss.Style
	pane       lipgloss.Style
	paneActive lipgloss.Style
	statusBar  lipgloss.Style
	error      lipgloss.Style
	dim        lipgloss.Style
	highlight  lipgloss.Style
	hint       lipgloss.Style
}

func newStyles() styles {
	return styles{
		header: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("12")).
			Padding(0, 1),
		pane: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("240")).
			Padding(0, 1),
		paneActive: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("12")).
			Padding(0, 1),
		statusBar: lipgloss.NewStyle().
			Foreground(lipgloss.Color("245")).
			Padding(0, 1),
		error: lipgloss.NewStyle().
			Foreground(lipgloss.Color("9")).
			Bold(true),
		dim: lipgloss.NewStyle().
			Foreground(lipgloss.Color("242")),
		highlight: lipgloss.NewStyle().
			Foreground(lipgloss.Color("11")),
		hint: lipgloss.NewStyle().
			Foreground(lipgloss.Color("245")),
	}
}
