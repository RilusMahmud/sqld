package duck

import "testing"

func TestIsMutation(t *testing.T) {
	cases := []struct {
		sql  string
		want bool
	}{
		{"SELECT * FROM users", false},
		{"  select 1", false},
		{"WITH cte AS (SELECT 1) SELECT * FROM cte", false},
		{"EXPLAIN SELECT * FROM users", false},
		{"DESCRIBE users", false},
		{"SHOW TABLES", false},
		{"-- comment\nSELECT 1", false},
		{"/* block */ SELECT 1", false},

		{"INSERT INTO t VALUES (1)", true},
		{"insert into t values (1)", true},
		{"UPDATE t SET x = 1", true},
		{"DELETE FROM t", true},
		{"DROP TABLE t", true},
		{"TRUNCATE t", true},
		{"ALTER TABLE t ADD COLUMN x INT", true},
		{"CREATE TABLE t (x INT)", true},
		{"CREATE VIEW v AS SELECT 1", true},
		{"COPY t TO 'out.csv'", true},
		{"ATTACH DATABASE 'foo.db'", true},
		{"PRAGMA table_info('t')", true},

		{"SET memory_limit='4GB'", false},
		{"SET threads=4", false},
		{"SET enable_progress_bar=true", false},
		{"SET schema='main'", true},

		{"SELECT 1; INSERT INTO t VALUES (1)", true},
		{"SELECT 1; SELECT 2", false},

		{"SELECT '; DROP TABLE t' AS injected", false}, // semicolon in string
		{"SELECT \"DROP\" FROM t", false},
	}
	for _, tc := range cases {
		t.Run(tc.sql, func(t *testing.T) {
			got := IsMutation(tc.sql)
			if got != tc.want {
				t.Errorf("IsMutation(%q) = %v, want %v", tc.sql, got, tc.want)
			}
		})
	}
}

func TestSplitStatements(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"SELECT 1", 1},
		{"SELECT 1;", 1},
		{"SELECT 1; SELECT 2", 2},
		{"SELECT ';' AS x", 1},
		{"SELECT '\\' AS x; SELECT 2", 2},
		{"-- foo;\nSELECT 1", 1},
		{"/* a; b */ SELECT 1", 1},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got := splitStatements(tc.in)
			if len(got) != tc.want {
				t.Errorf("splitStatements(%q) → %d stmts, want %d (%v)", tc.in, len(got), tc.want, got)
			}
		})
	}
}
