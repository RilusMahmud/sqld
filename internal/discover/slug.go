package discover

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
)

// Slug converts an arbitrary filename basename into a SQL-safe table name.
//
// Rules:
//  1. Lowercase
//  2. Replace runs of non-alphanumeric runes with a single underscore
//  3. Trim leading/trailing underscores
//  4. If empty after the above, return "table"
//  5. If the result starts with a digit, prefix with underscore
//
// The file extension is stripped first; callers that want to retain it
// (for collision avoidance) should pass an already-formatted name.
func Slug(name string) string {
	// Strip extension.
	if ext := filepath.Ext(name); ext != "" {
		name = strings.TrimSuffix(name, ext)
	}
	if name == "" {
		return "table"
	}

	var b strings.Builder
	b.Grow(len(name))
	prevUnderscore := false
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			prevUnderscore = false
			continue
		}
		if !prevUnderscore {
			b.WriteByte('_')
			prevUnderscore = true
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "table"
	}
	if r := []rune(out)[0]; r >= '0' && r <= '9' {
		out = "_" + out
	}
	return out
}

// ResolveCollisions assigns each file a unique table name.
//
// Strategy:
//  1. Compute bare slug from the basename.
//  2. For groups of files sharing a bare slug, only apply the format
//     suffix (e.g. "users_csv") when it actually disambiguates — i.e. the
//     colliding entries have distinct formats. Same-format collisions
//     (e.g. two `orders.csv` in different folders) skip the suffix step
//     and fall through to numeric disambiguation.
//  3. Numerically disambiguate any names that are still duplicated:
//     first occurrence keeps the bare name, subsequent occurrences get
//     `_2`, `_3`, etc.
//
// Input is a slice of (path, format) pairs; output is a parallel slice of
// table names in the same order.
func ResolveCollisions(files []FileEntry) []string {
	out := make([]string, len(files))

	// Pass 1: bare slugs.
	bare := make([]string, len(files))
	for i, f := range files {
		bare[i] = Slug(filepath.Base(f.Path))
		out[i] = bare[i]
	}

	// Pass 2: for each bare slug shared by multiple files, decide whether
	// the format suffix disambiguates. It only does when the colliding
	// entries have at least two distinct formats.
	groups := map[string][]int{}
	for i, n := range bare {
		groups[n] = append(groups[n], i)
	}
	for _, idx := range groups {
		if len(idx) < 2 {
			continue
		}
		formats := map[Format]int{}
		for _, i := range idx {
			formats[files[i].Format]++
		}
		if len(formats) < 2 {
			// All same format — suffixing won't help; let pass 3 number them.
			continue
		}
		// Apply the format suffix only where it actually disambiguates:
		// entries whose format is unique within the group get suffixed
		// (e.g. the lone JSON in {csv, json, csv} → `users_json`); the
		// remainder keep the bare slug and fall through to pass 3 for
		// numeric disambiguation (`users`, `users_2`).
		for _, i := range idx {
			if formats[files[i].Format] == 1 {
				out[i] = bare[i] + "_" + files[i].Format.String()
			}
		}
	}

	// Pass 3: numeric disambiguation for any remaining duplicates.
	used := map[string]int{}
	for i, n := range out {
		used[n]++
		if used[n] == 1 {
			continue
		}
		out[i] = fmt.Sprintf("%s_%d", n, used[n])
	}
	return out
}

// FileEntry is a discovered file paired with its format. Defined here to
// avoid an import cycle with walk.go.
type FileEntry struct {
	Path   string
	Format Format
	Size   int64
}
