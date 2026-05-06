package duck

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
)

// readUntilSentinel reads JSON arrays emitted by DuckDB on r until a result
// containing sentinel is seen, then returns the blocks emitted *before* the
// sentinel block.
//
// DuckDB -json mode emits one top-level JSON array per statement that
// produces rows. The runner appends a sentinel SELECT after the user's SQL,
// so the sentinel block always arrives last and unambiguously terminates
// the response.
//
// The reader tracks JSON nesting depth so brackets inside strings don't
// confuse it. ctx cancellation aborts the read.
//
// Cancellation note: when ctx fires, the inner readBlocks goroutine is
// still blocked on r.ReadRune until the next byte arrives. The caller
// (Client.Exec) MUST mark the client unhealthy on this path — otherwise
// the next Exec spawns a second reader on the same bufio.Reader and the
// two race for sentinel detection. Client.execLocked reads the unhealthy
// flag and restarts the subprocess before the next query.
func readUntilSentinel(ctx context.Context, r *bufio.Reader, errW *stderrWatcher, sentinel string) ([]string, string, error) {
	type result struct {
		blocks []string
		err    error
	}
	done := make(chan result, 1)
	go func() {
		blocks, err := readBlocks(r, sentinel)
		done <- result{blocks: blocks, err: err}
	}()

	select {
	case <-ctx.Done():
		return nil, errW.snapshot(), ctx.Err()
	case res := <-done:
		if res.err != nil {
			if errors.Is(res.err, io.EOF) {
				return res.blocks, errW.snapshot(), errors.New("duckdb subprocess closed unexpectedly")
			}
			return res.blocks, errW.snapshot(), res.err
		}
		return res.blocks, errW.snapshot(), nil
	}
}

// readBlocks reads top-level JSON arrays from r, accumulating each one as
// a string. Returns when an array containing sentinel is read; the sentinel
// block itself is dropped from the returned slice.
func readBlocks(r *bufio.Reader, sentinel string) ([]string, error) {
	var blocks []string
	var b strings.Builder
	depth := 0
	inString := false
	escape := false

	for {
		ch, _, err := r.ReadRune()
		if err != nil {
			return blocks, err
		}

		// Skip leading whitespace and stray characters between blocks.
		if depth == 0 && b.Len() == 0 {
			if ch != '[' {
				continue
			}
		}

		b.WriteRune(ch)

		if escape {
			escape = false
			continue
		}
		if inString {
			switch ch {
			case '\\':
				escape = true
			case '"':
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				block := b.String()
				b.Reset()
				if strings.Contains(block, sentinel) {
					return blocks, nil
				}
				blocks = append(blocks, block)
			}
		}
	}
}

// stderrWatcher concurrently drains a reader (DuckDB's stderr) and
// snapshots its accumulated content on demand. Necessary because a blocked
// stderr buffer can deadlock the subprocess.
type stderrWatcher struct {
	mu  sync.Mutex
	buf strings.Builder
}

func newStderrWatcher(r io.Reader) *stderrWatcher {
	w := &stderrWatcher{}
	go func() {
		s := bufio.NewScanner(r)
		s.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for s.Scan() {
			w.mu.Lock()
			w.buf.WriteString(s.Text())
			w.buf.WriteByte('\n')
			w.mu.Unlock()
		}
	}()
	return w
}

// snapshot returns the current stderr buffer and clears it.
func (w *stderrWatcher) snapshot() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	s := w.buf.String()
	w.buf.Reset()
	return s
}
