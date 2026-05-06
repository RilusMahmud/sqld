package duck

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// MinDuckDBVersion is the lowest DuckDB CLI version sqld supports. Older
// builds lack stable `-json` framing or modern reader semantics.
var MinDuckDBVersion = Version{Major: 0, Minor: 10, Patch: 0}

// Version is a parsed semver triple. Pre-release suffixes are stripped.
type Version struct {
	Major, Minor, Patch int
}

// String renders v as MAJOR.MINOR.PATCH.
func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// LessThan reports whether v is strictly older than other.
func (v Version) LessThan(other Version) bool {
	if v.Major != other.Major {
		return v.Major < other.Major
	}
	if v.Minor != other.Minor {
		return v.Minor < other.Minor
	}
	return v.Patch < other.Patch
}

var versionRe = regexp.MustCompile(`v?(\d+)\.(\d+)\.(\d+)`)

// ParseVersion extracts a semver triple from a `duckdb --version` line.
// Accepts forms like "v1.0.0", "0.10.2", "DuckDB 1.1.3 (build ...)" etc.
func ParseVersion(s string) (Version, error) {
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return Version{}, fmt.Errorf("no semver in %q", strings.TrimSpace(s))
	}
	v := Version{}
	v.Major, _ = strconv.Atoi(m[1])
	v.Minor, _ = strconv.Atoi(m[2])
	v.Patch, _ = strconv.Atoi(m[3])
	return v, nil
}

// ProbeVersion runs `<binary> --version` and parses the result.
func ProbeVersion(ctx context.Context, binary string) (Version, error) {
	if binary == "" {
		binary = "duckdb"
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, binary, "--version").Output()
	if err != nil {
		return Version{}, fmt.Errorf("run %s --version: %w", binary, err)
	}
	v, err := ParseVersion(string(out))
	if err != nil {
		return Version{}, fmt.Errorf("parse version output: %w", err)
	}
	return v, nil
}
