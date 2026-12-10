package cli_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aether-labs-org/plugins/cli/bmax/internal/cli"
)

// reuseRepo is a repository whose script `lint` appends a line to a file outside it; count reads the lines.
func reuseRepo(t *testing.T) (root string, count func() int) {
	t.Helper()
	r := repo(t)
	c := filepath.Join(t.TempDir(), "count")
	writeBmax(t, r, strings.Replace(minimalBmax, `lint: "true"`, fmt.Sprintf(`lint: "echo x >> %s"`, c), 1))
	return r, func() int {
		b, _ := os.ReadFile(c)
		return strings.Count(string(b), "\n")
	}
}

func TestGateFreshFlagRunsEverything(t *testing.T) {
	_, n := reuseRepo(t)
	if _, errb, rc := run("gate", "extra"); rc != 0 {
		t.Fatalf("first: rc=%d %s", rc, errb)
	}
	out, _, rc := run("gate", "extra")
	if rc != 0 || n() != 1 || !strings.Contains(out, "reused from run") {
		t.Fatalf("second gate: rc=%d ran=%d out=%q", rc, n(), out)
	}
	out, _, rc = run("gate", "extra", "--fresh")
	if rc != 0 || n() != 2 || strings.Contains(out, "reused") {
		t.Fatalf("--fresh: rc=%d ran=%d out=%q", rc, n(), out)
	}
	if _, _, rc := run("gate", "--fresh", "extra"); rc != 0 || n() != 3 {
		t.Fatalf("--fresh before the name: rc=%d ran=%d", rc, n())
	}
	if _, errb, rc := run("gate", "extra", "--bogus"); rc != cli.ExitUsage || !strings.Contains(errb, "unknown flag") {
		t.Fatalf("unknown flag: rc=%d %q", rc, errb)
	}
}

func TestRunScriptAlwaysRuns(t *testing.T) {
	_, n := reuseRepo(t)
	for i := 1; i <= 2; i++ {
		out, _, rc := run("run", "lint")
		if rc != 0 || n() != i || strings.Contains(out, "reused") {
			t.Fatalf("run %d: rc=%d ran=%d out=%q", i, rc, n(), out)
		}
	}
	// only gates store a PASS: the gate that follows runs the script itself and is the one to store it
	out, _, rc := run("gate", "extra")
	if rc != 0 || n() != 3 || strings.Contains(out, "reused") {
		t.Fatalf("gate after run: rc=%d ran=%d out=%q (a bmax run must not store)", rc, n(), out)
	}
	out, _, rc = run("gate", "extra")
	if rc != 0 || n() != 3 || !strings.Contains(out, "reused from run") {
		t.Fatalf("second gate: rc=%d ran=%d out=%q", rc, n(), out)
	}
}

// A FAIL of `bmax run <script>` on the state a gate stored a PASS for forgets that PASS.
func TestRunFailForgetsPass(t *testing.T) {
	r := repo(t)
	c := filepath.Join(t.TempDir(), "count")
	marker := filepath.Join(t.TempDir(), "marker")
	writeBmax(t, r, strings.Replace(minimalBmax, `lint: "true"`, fmt.Sprintf(`lint: "echo x >> %s; test ! -e %s"`, c, marker), 1))
	ran := func() int { b, _ := os.ReadFile(c); return strings.Count(string(b), "\n") }
	if _, errb, rc := run("gate", "extra"); rc != 0 {
		t.Fatalf("setup gate: rc=%d %s", rc, errb)
	}
	os.WriteFile(marker, nil, 0o644)
	if _, _, rc := run("run", "lint"); rc != 1 {
		t.Fatalf("run with the marker: rc=%d, want 1", rc)
	}
	out, _, rc := run("gate", "extra")
	if rc != 1 || ran() != 3 || strings.Contains(out, "reused") {
		t.Fatalf("the PASS before the failed run was served: rc=%d ran=%d out=%q", rc, ran(), out)
	}
}

// Extra arguments change the command: a run with them is never stored.
func TestRunScriptWithArgumentsNotStored(t *testing.T) {
	_, n := reuseRepo(t)
	if _, _, rc := run("run", "lint", "--", "extra"); rc != 0 && rc != 1 {
		t.Fatalf("rc=%d", rc)
	}
	out, _, _ := run("gate", "extra")
	if n() != 2 || strings.Contains(out, "reused") {
		t.Fatalf("a run with extra arguments was reused by a gate: ran=%d out=%q", n(), out)
	}
}

func TestGateJSONReusedFrom(t *testing.T) {
	reuseRepo(t)
	run("gate", "extra", "--json")
	out, _, rc := run("gate", "extra", "--json")
	var g struct {
		Scripts []struct {
			Status     string `json:"status"`
			ReusedFrom string `json:"reused_from"`
			ID         string `json:"id"`
		} `json:"scripts"`
	}
	if rc != 0 || json.Unmarshal([]byte(out), &g) != nil || len(g.Scripts) != 1 {
		t.Fatalf("rc=%d out=%q", rc, out)
	}
	if g.Scripts[0].Status != "pass" || g.Scripts[0].ReusedFrom == "" {
		t.Fatalf("script = %+v", g.Scripts[0])
	}
	if !strings.Contains(out, `"reused_from"`) {
		t.Fatal("reused_from missing from the JSON")
	}
}

func TestBMAXFreshEnvRunsEverything(t *testing.T) {
	_, n := reuseRepo(t)
	run("gate", "extra")
	t.Setenv("BMAX_FRESH", "1")
	run("gate", "extra")
	if n() != 2 {
		t.Fatalf("BMAX_FRESH=1: ran %d times, want 2", n())
	}
}
