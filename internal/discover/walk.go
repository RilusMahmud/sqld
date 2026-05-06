package discover

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	gitignore "github.com/sabhiram/go-gitignore"
)

// Options controls the walk behavior.
type Options struct {
	MaxDepth      int // 0 means unlimited
	IncludeHidden bool
	MaxFileSize   int64    // 0 = no limit
	Includes      []string // glob patterns; if non-empty, file must match one
	Excludes      []string // glob patterns; matching files are skipped
}

// DefaultOptions returns the default walk options per SPEC.md.
func DefaultOptions() Options {
	return Options{
		MaxDepth:    3,
		MaxFileSize: 5 * 1024 * 1024 * 1024, // 5 GB
	}
}

// Result is the outcome of a walk: discovered tables plus any non-fatal
// warnings (oversized files, unreadable directories).
type Result struct {
	Root     string
	Tables   []Table
	Warnings []string
}

// Table is a discovered file plus its assigned table name.
type Table struct {
	Name   string // SQL-safe table name
	Path   string // absolute path
	Format Format
	Size   int64
}

// Walk discovers data files under root. Symlinks are not followed.
//
// Files matching `.gitignore` patterns at the root are skipped. Hidden
// files are skipped unless opts.IncludeHidden.
func Walk(root string, opts Options) (*Result, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("abs path: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("stat root: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", abs)
	}

	var ignorer *gitignore.GitIgnore
	if data, err := os.ReadFile(filepath.Join(abs, ".gitignore")); err == nil {
		ignorer = gitignore.CompileIgnoreLines(strings.Split(string(data), "\n")...)
	}

	res := &Result{Root: abs}
	var entries []FileEntry

	walkErr := filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("skip %s: %v", p, err))
			return nil
		}
		if p == abs {
			return nil
		}
		// Depth check.
		if opts.MaxDepth > 0 {
			rel, _ := filepath.Rel(abs, p)
			depth := strings.Count(rel, string(filepath.Separator)) + 1
			if depth > opts.MaxDepth {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		base := d.Name()
		if !opts.IncludeHidden && strings.HasPrefix(base, ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if ignorer != nil {
			rel, _ := filepath.Rel(abs, p)
			if ignorer.MatchesPath(rel) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		if d.IsDir() {
			return nil
		}
		// Skip symlinks; we don't follow them.
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		f := ClassifyPath(p)
		if f == FormatUnknown {
			return nil
		}
		if !matchesGlobs(base, opts.Includes, true) {
			return nil
		}
		if matchesGlobs(base, opts.Excludes, false) {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("stat %s: %v", p, err))
			return nil
		}
		if opts.MaxFileSize > 0 && fi.Size() > opts.MaxFileSize {
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("skip oversize %s (%d bytes)", p, fi.Size()))
			return nil
		}
		entries = append(entries, FileEntry{Path: p, Format: f, Size: fi.Size()})
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("walk: %w", walkErr)
	}

	names := ResolveCollisions(entries)
	res.Tables = make([]Table, len(entries))
	for i, e := range entries {
		res.Tables[i] = Table{
			Name:   names[i],
			Path:   e.Path,
			Format: e.Format,
			Size:   e.Size,
		}
	}
	return res, nil
}

// matchesGlobs returns whether base matches any of patterns.
//
// emptyResult is what to return when patterns is empty (semantically
// distinct between Includes and Excludes).
func matchesGlobs(base string, patterns []string, emptyResult bool) bool {
	if len(patterns) == 0 {
		return emptyResult
	}
	for _, p := range patterns {
		if ok, _ := filepath.Match(p, base); ok {
			return true
		}
	}
	return false
}
