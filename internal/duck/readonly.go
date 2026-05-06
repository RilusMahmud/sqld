// Package duck manages the DuckDB subprocess: lifecycle, query framing,
// and read-only enforcement.
package duck

import (
	"regexp"
	"strings"
)

// allowedSetVars lists DuckDB SET targets that don't mutate persistent state
// and are safe to allow in read-only mode (mostly query-shape pragmas).
var allowedSetVars = map[string]bool{
	"memory_limit":            true,
	"threads":                 true,
	"enable_progress_bar":     true,
	"enable_object_cache":     true,
	"max_temp_directory_size": true,
}

// mutationRe matches the first non-comment token of statements that mutate
// state. Comments are stripped before this regex runs.
var mutationRe = regexp.MustCompile(`(?i)^\s*(insert|update|delete|drop|truncate|alter|create|copy\s+\S+\s+to|attach|detach|pragma|set)\b`)

// IsMutation reports whether sql appears to contain a statement that
// would mutate state. Multiple statements separated by `;` are each
// checked independently.
//
// This is a deliberately blunt regex check, not a parser. Treat false
// positives as acceptable; users who want full SQL can disable read-only.
func IsMutation(sql string) bool {
	for _, stmt := range splitStatements(sql) {
		stmt = stripComments(stmt)
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		m := mutationRe.FindStringSubmatch(stmt)
		if m == nil {
			continue
		}
		// Allow safe SET variables.
		if strings.EqualFold(strings.TrimSpace(m[1]), "set") {
			if isAllowedSet(stmt) {
				continue
			}
		}
		return true
	}
	return false
}

func isAllowedSet(stmt string) bool {
	// stmt starts with SET; pull out the variable name.
	rest := strings.TrimSpace(stmt[3:])
	// Optional "GLOBAL"/"SESSION" prefix.
	for _, prefix := range []string{"global ", "session ", "local "} {
		if strings.HasPrefix(strings.ToLower(rest), prefix) {
			rest = rest[len(prefix):]
			break
		}
	}
	// Variable name is the next token, terminated by space, =, or :=.
	end := strings.IndexAny(rest, " \t=:")
	if end < 0 {
		end = len(rest)
	}
	name := strings.ToLower(strings.TrimSpace(rest[:end]))
	return allowedSetVars[name]
}

// splitStatements splits sql on `;` boundaries, ignoring semicolons inside
// quoted strings or line/block comments.
func splitStatements(sql string) []string {
	var out []string
	var b strings.Builder
	type state int
	const (
		normal state = iota
		inSingle
		inDouble
		inLine
		inBlock
	)
	s := normal
	runes := []rune(sql)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch s {
		case normal:
			switch {
			case r == '\'':
				s = inSingle
				b.WriteRune(r)
			case r == '"':
				s = inDouble
				b.WriteRune(r)
			case r == '-' && i+1 < len(runes) && runes[i+1] == '-':
				s = inLine
				b.WriteString("--")
				i++
			case r == '/' && i+1 < len(runes) && runes[i+1] == '*':
				s = inBlock
				b.WriteString("/*")
				i++
			case r == ';':
				out = append(out, b.String())
				b.Reset()
			default:
				b.WriteRune(r)
			}
		case inSingle:
			b.WriteRune(r)
			if r == '\'' {
				s = normal
			}
		case inDouble:
			b.WriteRune(r)
			if r == '"' {
				s = normal
			}
		case inLine:
			b.WriteRune(r)
			if r == '\n' {
				s = normal
			}
		case inBlock:
			b.WriteRune(r)
			if r == '*' && i+1 < len(runes) && runes[i+1] == '/' {
				b.WriteRune('/')
				i++
				s = normal
			}
		}
	}
	if rem := strings.TrimSpace(b.String()); rem != "" {
		out = append(out, b.String())
	}
	return out
}

// stripComments removes line and block comments from a single statement.
func stripComments(stmt string) string {
	var b strings.Builder
	runes := []rune(stmt)
	for i := 0; i < len(runes); i++ {
		if runes[i] == '-' && i+1 < len(runes) && runes[i+1] == '-' {
			for i < len(runes) && runes[i] != '\n' {
				i++
			}
			continue
		}
		if runes[i] == '/' && i+1 < len(runes) && runes[i+1] == '*' {
			i += 2
			for i+1 < len(runes) && !(runes[i] == '*' && runes[i+1] == '/') {
				i++
			}
			i++ // skip closing /
			continue
		}
		b.WriteRune(runes[i])
	}
	return b.String()
}
