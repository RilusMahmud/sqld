package history

import (
	"context"
	"path/filepath"
	"testing"
)

func TestAddListPrune(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()

	for i, sql := range []string{"select 1", "select 2", "select 3"} {
		_, err := s.Add(ctx, Entry{
			Project:    "/proj/a",
			SQL:        sql,
			DurationMs: int64(10 + i),
			Rows:       int64(i),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	_, _ = s.Add(ctx, Entry{Project: "/proj/b", SQL: "select 4", Rows: 1})

	all, err := s.List(ctx, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 4 {
		t.Errorf("got %d entries, want 4", len(all))
	}

	a, err := s.List(ctx, "/proj/a", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != 3 {
		t.Errorf("project filter: got %d, want 3", len(a))
	}
	// Most recent first.
	if a[0].SQL != "select 3" {
		t.Errorf("ordering: got %q first, want %q", a[0].SQL, "select 3")
	}

	if err := s.Prune(ctx, 2); err != nil {
		t.Fatal(err)
	}
	after, _ := s.List(ctx, "", 0)
	if len(after) != 2 {
		t.Errorf("after prune got %d, want 2", len(after))
	}
}

func TestErrorEntry(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(filepath.Join(dir, "h.db"))
	defer s.Close()
	ctx := context.Background()
	_, err := s.Add(ctx, Entry{
		Project: "/p", SQL: "select bad", Rows: -1, Error: "Catalog Error: ...",
	})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.List(ctx, "", 0)
	if got[0].Error != "Catalog Error: ..." {
		t.Errorf("error not preserved: %q", got[0].Error)
	}
	if got[0].Rows != -1 {
		t.Errorf("rows on error: got %d, want -1", got[0].Rows)
	}
}
