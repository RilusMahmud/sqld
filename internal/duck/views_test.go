package duck

import (
	"strings"
	"testing"

	"github.com/RilusMahmud/sqld/internal/discover"
)

func TestViewSQL(t *testing.T) {
	tables := []discover.Table{
		{Name: "users", Path: "/data/users.csv", Format: discover.FormatCSV},
		{Name: "orders", Path: "/data/sub/orders.json", Format: discover.FormatJSON},
		{Name: "prices", Path: "/data/prices.parquet", Format: discover.FormatParquet},
	}
	got := ViewSQL(tables)
	for _, want := range []string{
		`CREATE OR REPLACE VIEW "users" AS SELECT * FROM read_csv_auto('/data/users.csv');`,
		`CREATE OR REPLACE VIEW "orders" AS SELECT * FROM read_json_auto('/data/sub/orders.json');`,
		`CREATE OR REPLACE VIEW "prices" AS SELECT * FROM read_parquet('/data/prices.parquet');`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing line: %q\n--- got ---\n%s", want, got)
		}
	}
}

func TestViewSQLEscapesQuotes(t *testing.T) {
	tables := []discover.Table{
		{Name: "weird", Path: "/data/o'malley.csv", Format: discover.FormatCSV},
	}
	got := ViewSQL(tables)
	if !strings.Contains(got, "'/data/o''malley.csv'") {
		t.Errorf("single quote not doubled: %s", got)
	}
}
