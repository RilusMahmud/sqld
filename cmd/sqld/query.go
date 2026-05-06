package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/RilusMahmud/sqld/internal/discover"
	"github.com/RilusMahmud/sqld/internal/duck"
	"github.com/RilusMahmud/sqld/internal/history"
	"github.com/RilusMahmud/sqld/internal/render"
)

func newQueryCmd() *cobra.Command {
	var (
		flags                commonFlags
		asJSON, asCSV, asTSV bool
	)
	cmd := &cobra.Command{
		Use:   "query <sql> [path]",
		Short: "Run a one-shot query against the folder.",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			sql := args[0]
			path := "."
			if len(args) == 2 {
				path = args[1]
			}
			applyNoColor(flags.NoColor)
			return runQuery(cmd.Context(), path, sql, queryOpts{
				JSON: asJSON, CSV: asCSV, TSV: asTSV,
				Common: flags,
			})
		},
	}
	flags.bind(cmd)
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON")
	cmd.Flags().BoolVar(&asCSV, "csv", false, "emit CSV")
	cmd.Flags().BoolVar(&asTSV, "tsv", false, "emit TSV")
	return cmd
}

type queryOpts struct {
	JSON, CSV, TSV bool
	Common         commonFlags
}

func runQuery(ctx context.Context, path, sql string, opts queryOpts) error {
	if opts.Common.ReadOnly && duck.IsMutation(sql) {
		return invocationError{msg: "mutating statements are rejected in read-only mode (use --read-only=false to override)"}
	}
	dopts, err := opts.Common.discoverOptions()
	if err != nil {
		return err
	}
	walk, err := discover.Walk(path, dopts)
	if err != nil {
		return fmt.Errorf("discover: %w", err)
	}

	startup, err := buildStartupSQL(walk.Tables, opts.Common.InitSQL)
	if err != nil {
		return err
	}
	c := duck.NewClient(opts.Common.clientConfig(startup))
	if err := c.Start(ctx); err != nil {
		return fmt.Errorf("start duckdb: %w", err)
	}
	defer c.Close()

	start := time.Now()
	res, execErr := c.Exec(ctx, sql)
	dur := time.Since(start)

	recordHistory(ctx, opts.Common.NoHistory, walk.Root, sql, dur, res, execErr)

	if execErr != nil {
		return fmt.Errorf("exec: %w", execErr)
	}

	if opts.Common.MaxRows > 0 && res != nil && len(res.Rows) > opts.Common.MaxRows {
		fmt.Fprintf(os.Stderr, "warning: showing %d of %d rows (--max-rows cap; use --max-rows=0 to disable)\n",
			opts.Common.MaxRows, len(res.Rows))
		res.Rows = res.Rows[:opts.Common.MaxRows]
	}

	switch {
	case opts.JSON:
		return render.JSON(os.Stdout, res)
	case opts.CSV:
		return render.CSV(os.Stdout, res, ',')
	case opts.TSV:
		return render.CSV(os.Stdout, res, '\t')
	default:
		return render.Table(os.Stdout, res)
	}
}

// buildStartupSQL concatenates view registration with optional --init-sql.
// Per SPEC's open-question resolution, init-sql runs *after* view
// registration so it can reference the generated views.
func buildStartupSQL(tables []discover.Table, initFile string) (string, error) {
	startup := duck.ViewSQL(tables)
	if initFile == "" {
		return startup, nil
	}
	data, err := os.ReadFile(initFile)
	if err != nil {
		return "", fmt.Errorf("read --init-sql: %w", err)
	}
	if len(data) == 0 {
		return startup, nil
	}
	if startup != "" && startup[len(startup)-1] != '\n' {
		startup += "\n"
	}
	return startup + string(data), nil
}

// recordHistory persists one entry. Logs (but does not fail) on store errors.
func recordHistory(ctx context.Context, disabled bool, project, sql string, dur time.Duration, res *duck.Result, execErr error) {
	if disabled {
		return
	}
	store, err := history.Open("")
	if err != nil {
		fmt.Fprintln(os.Stderr, "history disabled:", err)
		return
	}
	defer store.Close()
	abs, _ := filepath.Abs(project)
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
	if _, err := store.Add(ctx, entry); err != nil {
		fmt.Fprintln(os.Stderr, "history write failed:", err)
	}
}
