package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/RilusMahmud/sqld/internal/discover"
	"github.com/RilusMahmud/sqld/internal/duck"
	"github.com/RilusMahmud/sqld/internal/render"
)

func newSchemaCmd() *cobra.Command {
	var (
		flags  commonFlags
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "schema <table> [path]",
		Short: "Print a table's schema (DESCRIBE).",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			table := args[0]
			path := "."
			if len(args) == 2 {
				path = args[1]
			}
			applyNoColor(flags.NoColor)
			return runSchema(cmd.Context(), path, table, asJSON, flags)
		},
	}
	flags.bind(cmd)
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON")
	return cmd
}

func runSchema(ctx context.Context, path, table string, asJSON bool, flags commonFlags) error {
	dopts, err := flags.discoverOptions()
	if err != nil {
		return err
	}
	walk, err := discover.Walk(path, dopts)
	if err != nil {
		return fmt.Errorf("discover: %w", err)
	}
	c := duck.NewClient(flags.clientConfig(duck.ViewSQL(walk.Tables)))
	if err := c.Start(ctx); err != nil {
		return err
	}
	defer c.Close()
	res, err := c.Exec(ctx, fmt.Sprintf(`DESCRIBE "%s"`, sqlIdent(table)))
	if err != nil {
		return fmt.Errorf("describe: %w", err)
	}

	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		out := make([]map[string]any, len(res.Rows))
		for i, row := range res.Rows {
			m := make(map[string]any, len(res.Columns))
			for j, c := range res.Columns {
				m[c] = row[j]
			}
			out[i] = m
		}
		return enc.Encode(out)
	}
	return render.Table(os.Stdout, res)
}
