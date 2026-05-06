package main

import (
	"context"
	"fmt"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/RilusMahmud/sqld/internal/discover"
	"github.com/RilusMahmud/sqld/internal/duck"
	"github.com/RilusMahmud/sqld/internal/history"
	"github.com/RilusMahmud/sqld/internal/tui"
)

// runTUI launches the bubbletea TUI rooted at path. It blocks until the
// user quits. History and DuckDB resources are released on exit.
func runTUI(ctx context.Context, path string, flags commonFlags) error {
	dopts, err := flags.discoverOptions()
	if err != nil {
		return err
	}
	walk, err := discover.Walk(path, dopts)
	if err != nil {
		return fmt.Errorf("discover: %w", err)
	}

	startup, err := buildStartupSQL(walk.Tables, flags.InitSQL)
	if err != nil {
		return err
	}
	client := duck.NewClient(flags.clientConfig(startup))
	if err := client.Start(ctx); err != nil {
		return fmt.Errorf("start duckdb: %w", err)
	}
	defer client.Close()

	var store *history.Store
	if !flags.NoHistory {
		store, err = history.Open("")
		if err != nil {
			return fmt.Errorf("open history: %w", err)
		}
		defer store.Close()
	}

	abs, _ := filepath.Abs(path)
	model := tui.NewModel(tui.Config{
		Project:   abs,
		Tables:    walk.Tables,
		ReadOnly:  flags.ReadOnly,
		MaxRows:   flags.MaxRows,
		Client:    client,
		History:   store,
		DuckDBVer: client.Version().String(),
	})

	prog := tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err = prog.Run()
	return err
}
