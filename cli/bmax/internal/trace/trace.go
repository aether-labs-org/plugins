// Package trace is opt-in, low-overhead phase timing: with BMAX_TRACE=<file> every
// span appends "pid<TAB>phase<TAB>ms<TAB>detail" to <file>. Unset, every call is a no-op.
package trace

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

var (
	mu  sync.Mutex
	out *os.File
)

func init() {
	if p := os.Getenv("BMAX_TRACE"); p != "" {
		out, _ = os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	}
}

// Enabled reports whether tracing is on.
func Enabled() bool { return out != nil }

// Span starts a phase; call the returned func to record its duration.
func Span(phase string) func(detail ...string) {
	if out == nil {
		return func(...string) {}
	}
	t := time.Now()
	return func(detail ...string) {
		ms := float64(time.Since(t).Microseconds()) / 1000
		mu.Lock()
		fmt.Fprintf(out, "%d\t%s\t%.3f\t%s\n", os.Getpid(), phase, ms, strings.Join(detail, " "))
		mu.Unlock()
	}
}
