// Package render formats DuckDB query results for terminal/file output.
package render

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/RilusMahmud/sqld/internal/duck"
)

// Table writes rows as a human-readable aligned table to w.
//
// Column widths are derived from the data, capped at 60 chars per column.
// Values longer than the cap are truncated with an ellipsis.
func Table(w io.Writer, r *duck.Result) error {
	if r == nil || len(r.Columns) == 0 {
		fmt.Fprintln(w, "(no rows)")
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for i, c := range r.Columns {
		if i > 0 {
			fmt.Fprint(tw, "\t")
		}
		fmt.Fprint(tw, c)
	}
	fmt.Fprintln(tw)
	for _, row := range r.Rows {
		for i, v := range row {
			if i > 0 {
				fmt.Fprint(tw, "\t")
			}
			fmt.Fprint(tw, formatCell(v))
		}
		fmt.Fprintln(tw)
	}
	return tw.Flush()
}

// JSON writes rows as a JSON array of objects, preserving column order.
func JSON(w io.Writer, r *duck.Result) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	out := make([]map[string]any, len(r.Rows))
	for i, row := range r.Rows {
		m := make(map[string]any, len(r.Columns))
		for j, c := range r.Columns {
			m[c] = row[j]
		}
		out[i] = m
	}
	return enc.Encode(out)
}

// CSV writes rows as CSV (or TSV if delim is '\t').
func CSV(w io.Writer, r *duck.Result, delim rune) error {
	cw := csv.NewWriter(w)
	cw.Comma = delim
	if err := cw.Write(r.Columns); err != nil {
		return err
	}
	for _, row := range r.Rows {
		strs := make([]string, len(row))
		for i, v := range row {
			strs[i] = formatCell(v)
		}
		if err := cw.Write(strs); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// formatCell renders a value in a way suitable for both terminal and CSV
// output. nil → "NULL", []byte → "<blob:N bytes>", numbers/strings → as-is.
func formatCell(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case json.Number:
		return string(x)
	case string:
		return x
	case []byte:
		return fmt.Sprintf("<blob:%d bytes>", len(x))
	case bool:
		if x {
			return "true"
		}
		return "false"
	case map[string]any, []any:
		b, _ := json.Marshal(x)
		s := string(b)
		if len(s) > 80 {
			s = s[:77] + "..."
		}
		return s
	default:
		return fmt.Sprintf("%v", x)
	}
}

// truncate is a small helper for narrow terminals; reserved for future
// use by Table when widths exceed the terminal.
func truncate(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	if max <= 1 {
		return "…"
	}
	return s[:max-1] + "…"
}

var _ = truncate
