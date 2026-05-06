package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/RilusMahmud/sqld/internal/discover"
	"github.com/RilusMahmud/sqld/internal/duck"
)

func newLsCmd() *cobra.Command {
	var (
		flags    commonFlags
		asJSON   bool
		noCounts bool
	)
	cmd := &cobra.Command{
		Use:   "ls [path]",
		Short: "List discovered tables.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			applyNoColor(flags.NoColor)
			return runLs(cmd.Context(), path, asJSON, noCounts, flags)
		},
	}
	flags.bind(cmd)
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON")
	cmd.Flags().BoolVar(&noCounts, "no-counts", false, "skip row count probe (faster)")
	return cmd
}

// listingRow is the on-screen / JSON shape per discovered table.
//
// Rows is a pointer so the JSON output can distinguish "row count not
// probed" (omitted) from "0 rows" (zero) and from "probe failed" (-1).
type listingRow struct {
	Table  string `json:"table"`
	Format string `json:"format"`
	Size   int64  `json:"size_bytes"`
	Rows   *int64 `json:"rows,omitempty"`
	Path   string `json:"path"`
}

func runLs(ctx context.Context, path string, asJSON, noCounts bool, flags commonFlags) error {
	dopts, err := flags.discoverOptions()
	if err != nil {
		return err
	}
	walk, err := discover.Walk(path, dopts)
	if err != nil {
		return fmt.Errorf("discover: %w", err)
	}

	rows := make([]listingRow, len(walk.Tables))
	for i, t := range walk.Tables {
		rows[i] = listingRow{
			Table:  t.Name,
			Format: t.Format.String(),
			Size:   t.Size,
			Path:   t.Path,
		}
	}

	if !noCounts && len(walk.Tables) > 0 {
		if err := fillRowCounts(ctx, walk, flags, rows); err != nil {
			fmt.Fprintln(os.Stderr, "warning: row counts unavailable:", err)
		}
	}

	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(struct {
			Root     string       `json:"root"`
			Tables   []listingRow `json:"tables"`
			Warnings []string     `json:"warnings,omitempty"`
		}{walk.Root, rows, walk.Warnings})
	}

	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	if noCounts {
		fmt.Fprintln(tw, "table\tformat\tsize\tpath")
		for _, r := range rows {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.Table, r.Format, humanSize(r.Size), r.Path)
		}
	} else {
		fmt.Fprintln(tw, "table\tformat\tsize\trows\tpath")
		for _, r := range rows {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
				r.Table, r.Format, humanSize(r.Size), formatRowCount(r.Rows), r.Path)
		}
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	for _, w := range walk.Warnings {
		fmt.Fprintln(os.Stderr, "warning:", w)
	}
	return nil
}

// fillRowCounts queries DuckDB once per table for COUNT(*). Errors are
// stored as -1 so output stays consistent.
func fillRowCounts(ctx context.Context, walk *discover.Result, flags commonFlags, rows []listingRow) error {
	c := duck.NewClient(flags.clientConfig(duck.ViewSQL(walk.Tables)))
	if err := c.Start(ctx); err != nil {
		return err
	}
	defer c.Close()
	failed := int64(-1)
	for i, t := range walk.Tables {
		res, err := c.Exec(ctx, fmt.Sprintf(`SELECT count(*) AS n FROM "%s"`, sqlIdent(t.Name)))
		if err != nil {
			rows[i].Rows = &failed
			continue
		}
		if len(res.Rows) > 0 {
			if n, ok := asInt64(res.Rows[0][0]); ok {
				rows[i].Rows = &n
				continue
			}
		}
		rows[i].Rows = &failed
	}
	return nil
}

func formatRowCount(p *int64) string {
	if p == nil || *p < 0 {
		return "?"
	}
	return fmt.Sprintf("%d", *p)
}

func sqlIdent(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r == '"' {
			out = append(out, r, r)
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

// asInt64 best-effort coerces JSON-decoded values into int64.
func asInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case float64:
		return int64(x), true
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n, true
		}
		if f, err := x.Float64(); err == nil {
			return int64(f), true
		}
	}
	return 0, false
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for n2 := n / unit; n2 >= unit; n2 /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
