// Command sqld is a local SQL playground over a folder of data files,
// powered by DuckDB-as-subprocess.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var version = "dev"

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(exitCodeFor(err))
	}
}

func newRootCmd() *cobra.Command {
	var flags commonFlags
	cmd := &cobra.Command{
		Use:           "sqld [path]",
		Short:         "Local SQL playground over a folder of data files.",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) > 0 {
				path = args[0]
			}
			applyNoColor(flags.NoColor)
			return runTUI(cmd.Context(), path, flags)
		},
	}
	flags.bind(cmd)
	cmd.AddCommand(
		newQueryCmd(),
		newLsCmd(),
		newSchemaCmd(),
		newHistoryCmd(),
	)
	return cmd
}
