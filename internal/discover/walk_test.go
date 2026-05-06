package discover

import (
	"os"
	"path/filepath"
	"testing"
)

func setupFS(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mustWrite := func(rel, content string) {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("users.csv", "id,name\n1,a\n")
	mustWrite("orders.json", "[{\"id\":1}]")
	mustWrite("nested/logs.csv", "ts\n2024-01-01\n")
	mustWrite(".hidden.csv", "ignored")
	mustWrite("notes.txt", "skip me")
	mustWrite("deep/very/deep/file.csv", "id\n1\n")
	mustWrite(".gitignore", "secret.csv\n")
	mustWrite("secret.csv", "shh")
	return dir
}

func TestWalkDefault(t *testing.T) {
	dir := setupFS(t)
	res, err := Walk(dir, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}

	names := map[string]Table{}
	for _, tbl := range res.Tables {
		names[tbl.Name] = tbl
	}
	for _, want := range []string{"users", "orders", "logs"} {
		if _, ok := names[want]; !ok {
			t.Errorf("expected table %q, got %v", want, keys(names))
		}
	}
	if _, ok := names["hidden"]; ok {
		t.Errorf("hidden file should not be discovered")
	}
	if _, ok := names["secret"]; ok {
		t.Errorf(".gitignore'd file should not be discovered")
	}
	// Default depth=3; deep/very/deep/file.csv is depth 4 → skipped.
	if _, ok := names["file"]; ok {
		t.Errorf("file beyond max-depth should not be discovered")
	}
}

func TestWalkHidden(t *testing.T) {
	dir := setupFS(t)
	opts := DefaultOptions()
	opts.IncludeHidden = true
	res, err := Walk(dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, tbl := range res.Tables {
		if tbl.Name == "hidden" {
			return
		}
	}
	t.Errorf("expected hidden table when IncludeHidden=true")
}

func TestWalkExclude(t *testing.T) {
	dir := setupFS(t)
	opts := DefaultOptions()
	opts.Excludes = []string{"users.csv"}
	res, err := Walk(dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, tbl := range res.Tables {
		if tbl.Name == "users" {
			t.Errorf("users.csv should have been excluded")
		}
	}
}

func keys[K comparable, V any](m map[K]V) []K {
	out := make([]K, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
