package redact

import (
	"bytes"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

type countingWriter struct {
	writes int
	buf    bytes.Buffer
}

func (c *countingWriter) Write(p []byte) (int, error) { c.writes++; return c.buf.Write(p) }

// One write per line costs one syscall per line on output.log (a million for a verbose build): the writer must
// hand its destination large chunks, and still everything by Close.
func TestWriterBatchesWrites(t *testing.T) {
	var in strings.Builder
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&in, "line %d\n", i)
	}
	dst := &countingWriter{}
	w := New(nil).Writer(dst)
	w.Write([]byte(in.String()))
	w.Close()
	if dst.buf.String() != in.String() {
		t.Fatal("content changed")
	}
	if dst.writes > 4 {
		t.Fatalf("%d writes for 1000 lines; want a handful", dst.writes)
	}
}

// reference is String without any shortcut: every pattern on every line.
func reference(r *Redactor, s string) string {
	if r.values != nil {
		s = r.values.Replace(s)
	}
	for _, p := range patterns {
		s = p.ReplaceAllString(s, Placeholder)
	}
	return s
}

// A pre-filter may only skip lines no pattern can match: String must equal the reference on any line.
func TestStringEqualsReference(t *testing.T) {
	r := New([]string{"API_TOKEN=s3cr3t-value", "DB_PASSWORD=hunter2hunter2"})
	// token shapes as redact_test.go builds them (AWS's documented example key, a short JWT): real-looking ones
	// would trip the repository's own secret scan
	frags := []string{"AKIA", "ASIA", "AKIAIOSFODNN7EXAMPLE", "ASIAIOSFODNN7EXAMPLE", "gh", "ghp_", "ghs_", "gho_",
		"ghp_" + strings.Repeat("a1B2", 9), "ghr_" + strings.Repeat("Z", 40), "github_pat_", "github_pat_" + strings.Repeat("x_9", 8),
		"eyJ", "eyJhbGciOiJI.eyJzdWIiOiIx.SflKxwRJSMeKKF2QT4fw",
		"s3cr3t-value", "hunter2hunter2", "light", "high", "-----BEGIN RSA PRIVATE KEY-----", " ", "_", ".", "é", "\t", "x", "9"}
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 20000; i++ {
		var b strings.Builder
		for j := rng.Intn(8); j >= 0; j-- {
			b.WriteString(frags[rng.Intn(len(frags))])
		}
		line := b.String()
		if got, want := r.String(line), reference(r, line); got != want {
			t.Fatalf("String(%q) = %q, reference %q", line, got, want)
		}
	}
}

func BenchmarkWriter(b *testing.B) {
	var in strings.Builder
	for i := 0; i < 100000; i++ {
		fmt.Fprintf(&in, "[INFO] 2026-12-08 12:00:00 o.s.b.t.c.SpringBootTestContextBootstrapper Test %d PASSED in com.example.OrderServiceTest (took 12 ms)\n", i)
	}
	data := []byte(in.String())
	r := New([]string{"API_TOKEN=s3cr3t-value"})
	b.SetBytes(int64(len(data)))
	for i := 0; i < b.N; i++ {
		w := r.Writer(&bytes.Buffer{})
		for off := 0; off < len(data); off += 32 << 10 {
			w.Write(data[off:min(off+32<<10, len(data))])
		}
		w.Close()
	}
}

// fakeClock replaces the package clock for one test.
func fakeClock(t *testing.T) *time.Time {
	t.Helper()
	cur := time.Unix(1_000_000, 0)
	old := now
	now = func() time.Time { return cur }
	t.Cleanup(func() { now = old })
	return &cur
}

// A killed bmax must lose little of its log: when 250 ms passed since the last flush, a Write hands the redacted
// lines it holds to the destination without waiting for a chunk or Close.
func TestWriterFlushesAfterQuietPeriod(t *testing.T) {
	clock := fakeClock(t)
	r := New([]string{"API_TOKEN=supersecretvalue"})
	var dst bytes.Buffer
	w := r.Writer(&dst)
	w.Write([]byte("line one supersecretvalue\n"))
	if dst.Len() != 0 {
		t.Fatalf("flushed before the quiet period: %q", dst.String())
	}
	*clock = clock.Add(300 * time.Millisecond)
	w.Write([]byte("line two\n"))
	want := "line one " + Placeholder + "\n"
	if !strings.HasPrefix(dst.String(), want) {
		t.Fatalf("buffer %q does not start with %q", dst.String(), want)
	}
	w.Write([]byte("partial"))
	w.Close()
	if got, all := dst.String(), "line one "+Placeholder+"\nline two\npartial"; got != all {
		t.Fatalf("after Close: %q, want %q", got, all)
	}
}

func TestWriterKeepsChunkingWithinQuietPeriod(t *testing.T) {
	clock := fakeClock(t)
	var dst bytes.Buffer
	w := New(nil).Writer(&dst)
	w.Write([]byte("a\n"))
	*clock = clock.Add(10 * time.Millisecond)
	w.Write([]byte("b\n"))
	if dst.Len() != 0 {
		t.Fatalf("flushed early: %q", dst.String())
	}
	w.Close()
	if dst.String() != "a\nb\n" {
		t.Fatalf("got %q", dst.String())
	}
}
