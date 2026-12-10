package gate_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/aether-labs-org/plugins/cli/bmax/internal/config"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/gate"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/render"
)

// countGit puts a git shim first on PATH that logs every invocation, and returns a func that reads and resets
// the count.
func countGit(t *testing.T) func() int {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	shim := fmt.Sprintf("#!/bin/sh\necho x >> %q\nexec %q \"$@\"\n", log, real)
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

// The gate reads git once and filters per script: what a script adds is one `git status` after it, not the
// fingerprint, the change list and the rest that each script paid before.
func TestGateCapturesStateOnce(t *testing.T) {
	ids3, ids5 := names("s", 3), names("s", 5)
	var sc strings.Builder
	for _, id := range ids5 {
		fmt.Fprintf(&sc, "  %s: { run: \"true\", files: \"*.txt\" }\n", id)
	}
	e, d := setup(t, sc.String(), ids5, "")
	e.Fresh = true                                                // no lookups: this counts the work of running, not of reusing
	os.WriteFile(filepath.Join(d, "x.txt"), []byte("x\n"), 0o644) // in scope for every script
	calls := countGit(t)
	// the gate "g" holds the five scripts; build a three-script twin with the same scripts
	e3 := e
	cfg3 := *e.Cfg
	cfg3.Gates = map[string]config.Gate{"g": {Scripts: ids3}}
	e3.Cfg = &cfg3
	if _, err := gate.Run(context.Background(), e3, "g"); err != nil {
		t.Fatal(err)
	}
	n3 := calls()
	if _, err := gate.Run(context.Background(), e, "g"); err != nil {
		t.Fatal(err)
	}
	n5 := calls()
	t.Logf("git processes: 3 scripts %d, 5 scripts %d", n3, n5)
	if n5-n3 > 2 {
		t.Fatalf("two more scripts cost %d more git processes (%d -> %d); want at most 2 (one status each)", n5-n3, n3, n5)
	}
	if n3 > 24 {
		t.Fatalf("a 3-script gate spawned %d git processes; want a small constant", n3)
	}
}

func TestGateReportsTreeChange(t *testing.T) {
	e, _ := setup(t, "  w: \"echo x > out.txt\"\n  b: \"true\"\n", []string{"w", "b"}, "")
	r, err := gate.Run(context.Background(), e, "g")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.TreeChanged, []string{"out.txt"}) || r.TreeChangedMore != 0 {
		t.Fatalf("TreeChanged = %q (+%d)", r.TreeChanged, r.TreeChangedMore)
	}
	text := render.Gate(r)
	if !strings.Contains(text, "out.txt") || !strings.Contains(text, "add build outputs to .gitignore") {
		t.Fatalf("gate text does not name the change:\n%s", text)
	}
	if !strings.HasSuffix(strings.TrimRight(text, "\n"), r.ID) {
		t.Errorf("the verdict line must stay last:\n%s", text)
	}
}

func TestGateTreeChangeCapsPaths(t *testing.T) {
	e, _ := setup(t, "  w: \"for i in 1 2 3 4 5 6 7 8 9 10 11 12; do echo x > out$i.txt; done\"\n", []string{"w"}, "")
	r, _ := gate.Run(context.Background(), e, "g")
	if len(r.TreeChanged) != 10 || r.TreeChangedMore != 2 {
		t.Fatalf("TreeChanged = %q (+%d)", r.TreeChanged, r.TreeChangedMore)
	}
	if text := render.Gate(r); !strings.Contains(text, "and 2 more") {
		t.Fatalf("missing the overflow:\n%s", text)
	}
}

func TestGateNoTreeChangeNoWarning(t *testing.T) {
	e, _ := setup(t, "  a: \"true\"\n  b: \"true\"\n", []string{"a", "b"}, "")
	r, _ := gate.Run(context.Background(), e, "g")
	if len(r.TreeChanged) != 0 || strings.Contains(render.Gate(r), "changed the tree") {
		t.Fatalf("unexpected warning: %q", r.TreeChanged)
	}
}

// A script that writes a file the later scripts then see in scope: the later scripts get a fresh scope.
func TestGateRecapturesScopeAfterTreeChange(t *testing.T) {
	sc := "  w: \"echo x > gen.txt\"\n  s: { run: \"test -f gen.txt\", files: \"gen.txt\", pass_files: false }\n"
	e, _ := setup(t, sc, []string{"w", "s"}, "")
	r, _ := gate.Run(context.Background(), e, "g")
	if r.Scripts[1].Status != "pass" {
		t.Fatalf("the script after the writer was skipped or failed: %s %s", r.Scripts[1].Status, r.Scripts[1].Summary)
	}
}
