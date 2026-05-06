package duck

import (
	"fmt"
	"strings"

	"github.com/RilusMahmud/sqld/internal/discover"
)

// ViewSQL returns CREATE VIEW statements that register every discovered
// table against its underlying file path. The output is a single SQL
// blob safe to feed via DuckDB's `-init` argument or stdin.
//
// Paths are wrapped in single quotes with internal single quotes doubled
// (DuckDB SQL string escaping).
func ViewSQL(tables []discover.Table) string {
	var b strings.Builder
	for _, t := range tables {
		reader := t.Format.DuckReader()
		if reader == "" {
			continue
		}
		fmt.Fprintf(&b, "CREATE OR REPLACE VIEW %s AS SELECT * FROM %s('%s');\n",
			quoteIdent(t.Name), reader, escapeSQLString(t.Path),
		)
	}
	return b.String()
}

// quoteIdent wraps an identifier in double quotes, doubling any internal
// double quotes. The slug pipeline produces SQL-safe identifiers, but
// double-quoting also avoids reserved-word collisions (e.g. "order").
func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// escapeSQLString doubles single quotes for DuckDB string literals.
func escapeSQLString(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}
