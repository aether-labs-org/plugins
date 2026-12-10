package hook

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aether-labs-org/plugins/cli/bmax/internal/builtin"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/config"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/gate"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/script"
)

func runDirs(t *testing.T, d string) int {
	t.Helper()
	des, _ := os.ReadDir(filepath.Join(d, ".agents/run/runs"))
	return len(des)
}

// The agent runs `bmax gate fast` before it stops; the Stop hook must not run it a second time on the same state.
func TestStopSkipsAfterManualFastGate(t *testing.T) {
	d, cfg := project(t)
	r, err := gate.Run(context.Background(), script.Exec{Root: d, Cfg: cfg, BmaxVersion: Version}, "fast")
	if err != nil || r.Status != "pass" {
		t.Fatalf("manual gate: %v %s", err, r.Status)
	}
	before := runDirs(t, d)
	if out, _ := runStop(t, d, false); out != "" {
		t.Fatalf("stop output: %q", out)
	}
	if after := runDirs(t, d); after != before {
		t.Fatalf("the Stop hook ran the gate again (%d -> %d runs)", before, after)
	}
}

func TestStopRunsAfterEdit(t *testing.T) {
	d, cfg := project(t)
	if _, err := gate.Run(context.Background(), script.Exec{Root: d, Cfg: cfg, BmaxVersion: Version}, "fast"); err != nil {
		t.Fatal(err)
	}
	before := runDirs(t, d)
	write(t, d, "src/other.go", "package main\n")
	runStop(t, d, false)
	if after := runDirs(t, d); after <= before {
		t.Fatalf("an edit after the manual gate must make the hook run the gate (%d -> %d runs)", before, after)
	}
}

// A script that opted out of reuse makes the hook run the gate every turn, but not the scripts that can be reused.
func TestStopReuseFalseScriptRunsEveryTurn(t *testing.T) {
	d, _ := project(t)
	y := strings.Replace(bmaxYML, `check: { run: "test ! -e FAIL" }`, `check: { run: "test ! -e FAIL", reuse: false }`, 1)
	write(t, d, ".agents/bmax.yml", y)
	runStop(t, d, false)
	before := runDirs(t, d)
	runStop(t, d, false)
	if after := runDirs(t, d); after == before {
		t.Fatalf("a reuse: false script must run on every Stop")
	}
}

// A failure is never reused: the hook runs again on an unchanged failing tree (and relays it once).
func TestStopFailingTreeRunsAgain(t *testing.T) {
	d, _ := project(t)
	write(t, d, "FAIL", "x")
	runStop(t, d, false)
	before := runDirs(t, d)
	runStop(t, d, false)
	if after := runDirs(t, d); after == before {
		t.Fatal("the failing gate was not run again")
	}
}

// A green seen only through reuse (the Stop hook skips the gate) still ends the failure: the same failure after the fix is a
// new occurrence and blocks again.
func TestStopReusedGreenForgetsRelayedFailure(t *testing.T) {
	d, _ := project(t)
	runStop(t, d, false) // green, stored
	write(t, d, "FAIL", "x")
	if out, _ := runStop(t, d, false); !strings.Contains(out, `"decision"`) {
		t.Fatalf("the failure must block once: %q", out)
	}
	if err := os.Remove(filepath.Join(d, "FAIL")); err != nil {
		t.Fatal(err)
	}
	if out, _ := runStop(t, d, false); out != "" {
		t.Fatalf("fixed tree must be silent: %q", out)
	}
	write(t, d, "FAIL", "x")
	if out, _ := runStop(t, d, false); !strings.Contains(out, `"decision"`) {
		t.Fatalf("the same failure after a green is a new occurrence and must block again: %q", out)
	}
}

func TestPreToolUseProtectsReuseJSON(t *testing.T) {
	d, cfg := project(t)
	target := filepath.Join(d, ".agents/run/reuse.json")
	for _, setup := range []bool{false, true} {
		for _, tool := range []string{"Write", "Edit"} {
			dec := PreToolUse(d, cfg, Payload{Tool: tool, FilePath: target, Cwd: d}, setup)
			if dec.Kind == "allow" || !strings.Contains(dec.Reason, "engine") {
				t.Errorf("%s (setup=%v) on reuse.json: %+v", tool, setup, dec)
			}
		}
	}
	for _, c := range []string{`echo '{}' > .agents/run/reuse.json`, "cp /tmp/x .agents/run/reuse.json", "tee .agents/run/reuse.json < /dev/null", "sed -i s/a/b/ .agents/run/reuse.json"} {
		if dec := PreToolUse(d, cfg, Payload{Tool: "Bash", Command: c, Cwd: d}, false); dec.Kind != "deny" {
			t.Errorf("%q: %+v", c, dec)
		}
	}
	// the rest of the local state stays writable, as today
	for _, c := range []string{`echo x > .agents/run/stop-state.json`, "echo x > .agents/run/handoff.md"} {
		if dec := PreToolUse(d, cfg, Payload{Tool: "Bash", Command: c, Cwd: d}, false); dec.Kind != "allow" {
			t.Errorf("%q: %+v", c, dec)
		}
	}
}

// A failure the hook cannot see in the key (a file outside the repository) must not leave the PASS before it standing.
func TestStopDoesNotSkipAfterFreshFailure(t *testing.T) {
	d, _ := project(t)
	marker := filepath.Join(t.TempDir(), "marker")
	write(t, d, ".agents/bmax.yml", strings.Replace(bmaxYML, `check: { run: "test ! -e FAIL" }`, `check: { run: "test ! -e `+marker+`" }`, 1))
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "marker")
	cfg, err := config.LoadValid(d, builtin.Default().Validator())
	if err != nil {
		t.Fatal(err)
	}
	ex := script.Exec{Root: d, Cfg: cfg, BmaxVersion: Version}
	if r, err := gate.Run(context.Background(), ex, "fast"); err != nil || r.Status != "pass" {
		t.Fatalf("setup: %v %s", err, r.Status)
	}
	write(t, filepath.Dir(marker), "marker", "x")
	ex.Fresh = true
	if r, err := gate.Run(context.Background(), ex, "fast"); err != nil || r.Status != "fail" {
		t.Fatalf("--fresh: %v %s, want fail", err, r.Status)
	}
	before := runDirs(t, d)
	runStop(t, d, false)
	if after := runDirs(t, d); after == before {
		t.Fatal("the Stop hook skipped the gate on the strength of a PASS the failure had made stale")
	}
}

// A Stop that has to run the fast gate reads the work tree once: the state its reuse check read is the state the
// gate runs on. Captures and fingerprints are the statuses with --branch: the capture and the final fingerprint.
func TestStopRunsTheGateOnTheStateItChecked(t *testing.T) {
	d, _ := project(t)
	write(t, d, "src/other.go", "package main\n")
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	shim := fmt.Sprintf("#!/bin/sh\ncase \" $* \" in *\" status \"*\" --branch \"*) echo x >> %q ;; esac\nexec %q \"$@\"\n", log, real)
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	before := runDirs(t, d)
	runStop(t, d, false)
	if runDirs(t, d) <= before {
		t.Fatal("the hook did not run the gate after an edit")
	}
	b, _ := os.ReadFile(log)
	if n := strings.Count(string(b), "x\n"); n != 2 {
		t.Fatalf("%d captures or fingerprints in one Stop; want 2 (the capture, the final fingerprint)", n)
	}
}
