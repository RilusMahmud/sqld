package main

import "errors"

// Exit codes:
//
//	0 — success
//	1 — query error or other runtime failure
//	2 — invocation error (bad flags, no DuckDB on PATH)
func exitCodeFor(err error) int {
	if err == nil {
		return 0
	}
	var ie invocationError
	if errors.As(err, &ie) {
		return 2
	}
	return 1
}

type invocationError struct{ msg string }

func (e invocationError) Error() string { return e.msg }
