package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/RilusMahmud/sqld/internal/discover"
	"github.com/RilusMahmud/sqld/internal/duck"
)

// commonFlags carries the shared subset of CLI flags used by both `sqld`
// (TUI) and `sqld query`. Exposed in one place so the spec table and the
// implementation stay in sync.
type commonFlags struct {
	Depth     int
	Hidden    bool
	MaxFile   string
	Includes  []string
	Excludes  []string
	DuckDB    string
	Memory    string
	Threads   int
	InitSQL   string
	ReadOnly  bool
	NoHistory bool
	NoColor   bool
	MaxRows   int
}

func (f *commonFlags) bind(cmd *cobra.Command) {
	cmd.Flags().IntVar(&f.Depth, "depth", 3, "max walk depth (1 = top level only)")
	cmd.Flags().BoolVar(&f.Hidden, "hidden", false, "include dotfiles")
	cmd.Flags().StringVar(&f.MaxFile, "max-file", "5GB", "skip files larger than this (e.g. 500MB, 2GB)")
	cmd.Flags().StringSliceVar(&f.Includes, "include", nil, "glob to include (repeatable)")
	cmd.Flags().StringSliceVar(&f.Excludes, "exclude", nil, "glob to exclude (repeatable)")
	cmd.Flags().StringVar(&f.DuckDB, "duckdb", "duckdb", "path to duckdb binary")
	cmd.Flags().StringVar(&f.Memory, "memory", "", "DuckDB memory_limit (e.g. 4GB)")
	cmd.Flags().IntVar(&f.Threads, "threads", 0, "DuckDB threads (0 = default)")
	cmd.Flags().StringVar(&f.InitSQL, "init-sql", "", "file of SQL to run before any user query")
	cmd.Flags().BoolVar(&f.ReadOnly, "read-only", true, "reject mutating statements")
	cmd.Flags().BoolVar(&f.NoHistory, "no-history", false, "don't read or write query history")
	cmd.Flags().BoolVar(&f.NoColor, "no-color", false, "disable ANSI color output")
	cmd.Flags().IntVar(&f.MaxRows, "max-rows", 10000, "cap rows materialized in memory (0 = unlimited)")
}

func (f *commonFlags) discoverOptions() (discover.Options, error) {
	maxFile, err := parseSize(f.MaxFile)
	if err != nil {
		return discover.Options{}, fmt.Errorf("--max-file: %w", err)
	}
	return discover.Options{
		MaxDepth:      f.Depth,
		IncludeHidden: f.Hidden,
		MaxFileSize:   maxFile,
		Includes:      f.Includes,
		Excludes:      f.Excludes,
	}, nil
}

func (f *commonFlags) clientConfig(startupSQL string) duck.ClientConfig {
	return duck.ClientConfig{
		Binary:      f.DuckDB,
		MemoryLimit: f.Memory,
		Threads:     f.Threads,
		StartupSQL:  startupSQL,
	}
}

// parseSize accepts inputs like "5GB", "500MB", "1.5gb", "1024" (bytes).
// Suffixes recognized: B, KB, MB, GB, TB. Returns 0 for empty.
func parseSize(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "0" {
		return 0, nil
	}
	upper := strings.ToUpper(s)
	multiplier := int64(1)
	for _, sfx := range []struct {
		s string
		m int64
	}{
		{"TB", 1 << 40},
		{"GB", 1 << 30},
		{"MB", 1 << 20},
		{"KB", 1 << 10},
		{"B", 1},
	} {
		if strings.HasSuffix(upper, sfx.s) {
			multiplier = sfx.m
			upper = strings.TrimSuffix(upper, sfx.s)
			break
		}
	}
	upper = strings.TrimSpace(upper)
	n, err := strconv.ParseFloat(upper, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	if n < 0 {
		return 0, fmt.Errorf("size must be non-negative: %q", s)
	}
	return int64(n * float64(multiplier)), nil
}

// applyNoColor honors --no-color and the NO_COLOR env var. Sets
// CLICOLOR_FORCE off so lipgloss / tabwriter render plain text.
func applyNoColor(no bool) {
	if no || os.Getenv("NO_COLOR") != "" {
		os.Setenv("NO_COLOR", "1")
	}
}
