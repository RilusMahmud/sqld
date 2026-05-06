package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/RilusMahmud/sqld/internal/history"
)

func newHistoryCmd() *cobra.Command {
	var (
		asJSON  bool
		project string
		limit   int
	)
	cmd := &cobra.Command{
		Use:   "history",
		Short: "Print stored query history.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runHistory(cmd.Context(), asJSON, project, limit)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", true, "emit JSON")
	cmd.Flags().StringVar(&project, "project", "", "filter to a project root (absolute path)")
	cmd.Flags().IntVar(&limit, "limit", 0, "max entries to print (0 = all)")
	return cmd
}

func runHistory(ctx context.Context, asJSON bool, project string, limit int) error {
	store, err := history.Open("")
	if err != nil {
		return fmt.Errorf("open history: %w", err)
	}
	defer store.Close()
	if project != "" {
		project, _ = filepath.Abs(project)
	}
	entries, err := store.List(ctx, project, limit)
	if err != nil {
		return err
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(entries)
	}
	for _, e := range entries {
		fmt.Printf("%s  %s  %dms  %s\n",
			e.TS.Local().Format("2006-01-02 15:04:05"),
			e.Project, e.DurationMs, e.SQL)
	}
	return nil
}
