package gate_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aether-labs-org/plugins/cli/bmax/internal/gate"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/result"
)

// statusCalls puts a git shim first on PATH that counts `git status` and returns a func that reads and resets it.
func statusCalls(t *testing.T) func() int {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	shim := fmt.Sprintf("#!/bin/sh\nfor a in \"$@\"; do [ \"$a\" = status ] && echo x >> %q; done\nexec %q \"$@\"\n", log, real)
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() int {
		b, _ := os.ReadFile(log)
		os.Remove(log)
		return strings.Count(string(b), "x\n")
	}
}

// The Stop hook's step reads the work tree once: one capture decides on reuse and is the state the gate runs on.
// One external script: the capture, the check after the script and the final fingerprint are the three statuses.
// Then, with nothing changed, it reuses on one capture and runs nothing.
func TestRunUnlessReusableReadsTreeOnce(t *testing.T) {
	e, d := setup(t, "  a: \"true\"\n", []string{"a"}, "")
	os.WriteFile(filepath.Join(d, "new.txt"), []byte("n\n"), 0o644)
	calls := statusCalls(t)
	skipped, r, err := gate.RunUnlessReusable(context.Background(), e, "g")
	if err != nil || skipped || r.Status != result.Pass {
		t.Fatalf("first: skipped=%v status=%v err=%v", skipped, r.Status, err)
	}
	if n := calls(); n != 3 {
		t.Fatalf("%d git status calls; want 3 (one capture, after the script, final fingerprint)", n)
	}
	skipped, _, err = gate.RunUnlessReusable(context.Background(), e, "g")
	if err != nil || !skipped {
		t.Fatalf("second: skipped=%v err=%v; want a reuse", skipped, err)
	}
	if n := calls(); n != 1 {
		t.Fatalf("%d git status calls to reuse; want 1", n)
	}
}

// Another gate holds the lock and writes a file before it lets go: the state is read after the lock is taken, so
// the scripts see that file. (Read before the lock, the state would miss bad.txt: the lint would pass on ok.txt
// alone, a false green.)
func TestRunUnlessReusableReadsTheTreeUnderTheLock(t *testing.T) {
	e, d := setup(t, "  lint: { run: \"! grep -l BAD\", files: \"*.txt\" }\n", []string{"lint"}, "")
	os.WriteFile(filepath.Join(d, "ok.txt"), []byte("fine\n"), 0o644)
	lock := filepath.Join(d, ".agents", "run", "gate.lock")
	os.MkdirAll(filepath.Dir(lock), 0o700)
	if err := os.WriteFile(lock, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(200 * time.Millisecond)
		os.WriteFile(filepath.Join(d, "bad.txt"), []byte("BAD\n"), 0o644) // the other gate changed the tree
		os.Remove(lock)
	}()
	skipped, r, err := gate.RunUnlessReusable(context.Background(), e, "g")
	if err != nil || skipped {
		t.Fatalf("skipped=%v err=%v", skipped, err)
	}
	if r.Status != result.Fail {
		t.Fatalf("status %v: the lint did not see bad.txt, written by the gate that held the lock", r.Status)
	}
}
