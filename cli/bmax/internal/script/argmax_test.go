package script

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// ARG_MAX does not change while bmax runs: one getconf per process, not one per script attempt.
func TestDefaultMaxArgRunsGetconfOnce(t *testing.T) {
	real, err := exec.LookPath("getconf")
	if err != nil {
		t.Skip("getconf not found")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	shim := fmt.Sprintf("#!/bin/sh\necho x >> %q\nexec %q \"$@\"\n", log, real)
	os.WriteFile(filepath.Join(dir, "getconf"), []byte(shim), 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	a, b, c := DefaultMaxArg(), DefaultMaxArg(), DefaultMaxArg()
	got, _ := os.ReadFile(log)
	if n := strings.Count(string(got), "x\n"); n > 1 || a != b || b != c {
		t.Fatalf("getconf ran %d times (%d %d %d)", n, a, b, c)
	}
}
