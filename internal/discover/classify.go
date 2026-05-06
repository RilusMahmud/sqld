// Package discover walks a directory and classifies files by their
// expected DuckDB reader function.
package discover

import (
	"path/filepath"
	"strings"
)

// Format identifies a recognized data-file format.
type Format int

const (
	FormatUnknown Format = iota
	FormatCSV
	FormatTSV
	FormatJSON
	FormatJSONL
	FormatParquet
	FormatXLSX
	FormatArrow
)

// String returns the canonical short name of the format.
func (f Format) String() string {
	switch f {
	case FormatCSV:
		return "csv"
	case FormatTSV:
		return "tsv"
	case FormatJSON:
		return "json"
	case FormatJSONL:
		return "jsonl"
	case FormatParquet:
		return "parquet"
	case FormatXLSX:
		return "xlsx"
	case FormatArrow:
		return "arrow"
	default:
		return "unknown"
	}
}

// DuckReader returns the DuckDB reader function name for the format.
//
// The returned name is the bare function (e.g. "read_csv_auto"); the view
// generator wraps it with the appropriate path argument.
func (f Format) DuckReader() string {
	switch f {
	case FormatCSV, FormatTSV:
		return "read_csv_auto"
	case FormatJSON, FormatJSONL:
		return "read_json_auto"
	case FormatParquet:
		return "read_parquet"
	case FormatXLSX:
		return "read_xlsx"
	case FormatArrow:
		return "read_arrow"
	default:
		return ""
	}
}

// ClassifyExt returns the Format implied by a file's extension. The
// extension may include or omit the leading dot, in any case.
//
// Returns FormatUnknown for unrecognized extensions.
func ClassifyExt(ext string) Format {
	ext = strings.ToLower(strings.TrimPrefix(ext, "."))
	switch ext {
	case "csv":
		return FormatCSV
	case "tsv":
		return FormatTSV
	case "json":
		return FormatJSON
	case "jsonl", "ndjson":
		return FormatJSONL
	case "parquet", "pq":
		return FormatParquet
	case "xlsx":
		return FormatXLSX
	case "arrow", "feather":
		return FormatArrow
	default:
		return FormatUnknown
	}
}

// ClassifyPath is a convenience over ClassifyExt that takes a full path.
func ClassifyPath(path string) Format {
	return ClassifyExt(filepath.Ext(path))
}
