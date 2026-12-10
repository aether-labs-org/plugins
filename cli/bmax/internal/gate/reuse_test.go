package gate_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aether-labs-org/plugins/cli/bmax/internal/config"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/evidence"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/gate"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/render"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/result"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/script"
)

// counter returns the path of a file outside the repository and a func that counts its lines: a script that
// appends a line to it leaves proof that it ran.
func counter(t *testing.T) (string, func() int) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "count")
	return p, func() int {
		b, _ := os.ReadFile(p)
		return strings.Count(string(b), "\n")
	}
}

func gateRun(t *testing.T, e script.Exec) gate.Result {
	t.Helper()
	r, err := gate.Run(context.Background(), e, "g")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func reuseJSON(d string) string {
	b, _ := os.ReadFile(filepath.Join(d, ".agents", "run", "reuse.json"))
	return string(b)
}

func TestGateReusesUnchangedPass(t *testing.T) {
	c, n := counter(t)
	e, _ := setup(t, fmt.Sprintf("  a: \"echo x >> %s\"\n", c), []string{"a"}, "")
	first := gateRun(t, e)
	second := gateRun(t, e)
	if n() != 1 {
		t.Fatalf("the script ran %d times; the second gate must reuse the PASS", n())
	}
	got := second.Scripts[0]
	if got.Status != result.Pass || got.ReusedFrom != first.Scripts[0].ID {
		t.Fatalf("second result: status=%s reused_from=%q, want a reuse of %s", got.Status, got.ReusedFrom, first.Scripts[0].ID)
	}
	if second.Status != result.Pass {
		t.Fatalf("gate status %s", second.Status)
	}
	if text := render.Gate(second); !strings.Contains(text, "reused from run "+first.Scripts[0].ID) {
		t.Fatalf("the text does not say it was reused:\n%s", text)
	}
}

func TestGateStagingForcesRun(t *testing.T) {
	c, n := counter(t)
	e, d := setup(t, fmt.Sprintf("  a: \"echo x >> %s\"\n", c), []string{"a"}, "")
	os.WriteFile(filepath.Join(d, "new.txt"), []byte("x\n"), 0o644)
	gateRun(t, e)
	sh(t, d, "add", "new.txt") // the work tree is identical; what a scanner of the staged content sees is not
	r := gateRun(t, e)
	if n() != 2 || r.Scripts[0].ReusedFrom != "" {
		t.Fatalf("staging a file after a PASS must force a new run: ran %d times, reused_from=%q", n(), r.Scripts[0].ReusedFrom)
	}
}

func TestGateEditForcesRun(t *testing.T) {
	c, n := counter(t)
	e, d := setup(t, fmt.Sprintf("  a: \"echo x >> %s\"\n", c), []string{"a"}, "")
	gateRun(t, e)
	os.WriteFile(filepath.Join(d, ".gitignore"), []byte(".agents/run/\n# edited\n"), 0o644)
	gateRun(t, e)
	if n() != 2 {
		t.Fatalf("ran %d times after an edit, want 2", n())
	}
}

func TestGateReuseFalseAlwaysRuns(t *testing.T) {
	c, n := counter(t)
	e, _ := setup(t, fmt.Sprintf("  a: { run: \"echo x >> %s\", reuse: false }\n", c), []string{"a"}, "")
	gateRun(t, e)
	r := gateRun(t, e)
	if n() != 2 || r.Scripts[0].ReusedFrom != "" || r.Scripts[0].ReuseKey != "" {
		t.Fatalf("reuse: false: ran %d times, reused_from=%q key=%q", n(), r.Scripts[0].ReusedFrom, r.Scripts[0].ReuseKey)
	}
	if strings.Contains(reuseJSON(e.Root), `"script": "a"`) {
		t.Fatalf("a reuse: false script was stored:\n%s", reuseJSON(e.Root))
	}
}

func TestGateFreshRuns(t *testing.T) {
	c, n := counter(t)
	e, _ := setup(t, fmt.Sprintf("  a: \"echo x >> %s\"\n", c), []string{"a"}, "")
	gateRun(t, e)
	e.Fresh = true
	r := gateRun(t, e)
	if n() != 2 || r.Scripts[0].ReusedFrom != "" {
		t.Fatalf("--fresh: ran %d times", n())
	}
	// a fresh PASS is stored: the next ordinary gate reuses it
	e.Fresh = false
	r = gateRun(t, e)
	if n() != 2 || r.Scripts[0].ReusedFrom == "" {
		t.Fatalf("the PASS of a fresh run was not stored (ran %d times, reused_from=%q)", n(), r.Scripts[0].ReusedFrom)
	}
}

func TestGateEnvFreshRuns(t *testing.T) {
	c, n := counter(t)
	e, _ := setup(t, fmt.Sprintf("  a: \"echo x >> %s\"\n", c), []string{"a"}, "")
	gateRun(t, e)
	t.Setenv("BMAX_FRESH", "1")
	gateRun(t, e)
	if n() != 2 {
		t.Fatalf("BMAX_FRESH=1: ran %d times, want 2", n())
	}
	if gate.Reusable(e, "g") {
		t.Fatal("Reusable must be false under BMAX_FRESH=1")
	}
}

// A gate that changes the tree stores nothing: the PASS describes a state that no longer exists.
func TestGateTreeChangeStoresNothing(t *testing.T) {
	c, n := counter(t)
	e, d := setup(t, fmt.Sprintf("  w: \"echo x > out-$$.txt; echo x >> %s\"\n", c), []string{"w"}, "")
	r := gateRun(t, e)
	if len(r.TreeChanged) != 1 {
		t.Fatalf("TreeChanged = %v", r.TreeChanged)
	}
	if got := reuseJSON(d); strings.Contains(got, `"script"`) {
		t.Fatalf("a gate that changed the tree stored an entry:\n%s", got)
	}
	gateRun(t, e)
	if n() != 2 {
		t.Fatalf("ran %d times, want 2", n())
	}
}

func TestGateRetriedPassNotStored(t *testing.T) {
	c, n := counter(t)
	marker := filepath.Join(t.TempDir(), "marker")
	cmd := fmt.Sprintf("test -e %s || { touch %s; exit 1; }; echo x >> %s", marker, marker, c)
	e, _ := setup(t, fmt.Sprintf("  a: { run: %q, retries: 1 }\n", cmd), []string{"a"}, "")
	r := gateRun(t, e)
	if r.Scripts[0].Status != result.Pass || r.Scripts[0].Attempts != 2 {
		t.Fatalf("setup: status=%s attempts=%d", r.Scripts[0].Status, r.Scripts[0].Attempts)
	}
	r = gateRun(t, e)
	if r.Scripts[0].ReusedFrom != "" || n() != 2 {
		t.Fatalf("a PASS after a retry was reused (ran %d times)", n())
	}
	r = gateRun(t, e)
	if r.Scripts[0].ReusedFrom == "" || n() != 2 {
		t.Fatalf("a first-try PASS must be reused (ran %d times)", n())
	}
}

func TestGateFailureNotStoredPassNeighbourIs(t *testing.T) {
	c, n := counter(t)
	e, _ := setup(t, fmt.Sprintf("  ok: \"echo x >> %s\"\n  bad: \"false\"\n", c), []string{"ok", "bad"}, "")
	gateRun(t, e)
	r := gateRun(t, e)
	if n() != 1 || r.Scripts[0].ReusedFrom == "" || r.Scripts[1].ReusedFrom != "" || r.Scripts[1].Status != result.Fail {
		t.Fatalf("ran ok %d times; reused ok=%q bad=%q status=%s", n(), r.Scripts[0].ReusedFrom, r.Scripts[1].ReusedFrom, r.Scripts[1].Status)
	}
	if r.Status != result.Fail {
		t.Fatalf("gate status %s", r.Status)
	}
}

func TestGateCancelledStoresNothing(t *testing.T) {
	c, _ := counter(t)
	e, d := setup(t, fmt.Sprintf("  b: \"echo x >> %s\"\n  slow: \"sleep 5\"\n", c), []string{"b", "slow"}, "")
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(600 * time.Millisecond); cancel() }()
	r, _ := gate.Run(ctx, e, "g")
	if len(r.Scripts) < 2 || r.Scripts[1].Status == result.Pass {
		t.Fatalf("setup: the slow script was not interrupted: %+v", r.Scripts)
	}
	if got := reuseJSON(d); strings.Contains(got, `"script"`) {
		t.Fatalf("an interrupted gate stored entries:\n%s", got)
	}
}

func TestGateErroringScriptStoresNothing(t *testing.T) {
	c, _ := counter(t)
	// the declared report is never written: the script errors, and the gate stores nothing, not even the PASS before it
	e, d := setup(t, fmt.Sprintf("  b: \"echo x >> %s\"\n  rep: { run: \"true\", reports: \"nothing-here.xml\", format: junit }\n", c), []string{"b", "rep"}, "")
	r := gateRun(t, e)
	if r.Scripts[1].Status != result.Error {
		t.Fatalf("setup: status=%s", r.Scripts[1].Status)
	}
	if got := reuseJSON(d); strings.Contains(got, `"script"`) {
		t.Fatalf("a gate with an errored script stored entries:\n%s", got)
	}
}

func TestGateGitmodulesDisablesReuse(t *testing.T) {
	c, n := counter(t)
	e, d := setup(t, fmt.Sprintf("  a: \"echo x >> %s\"\n", c), []string{"a"}, "")
	os.WriteFile(filepath.Join(d, ".gitmodules"), nil, 0o644)
	gateRun(t, e)
	gateRun(t, e)
	if n() != 2 {
		t.Fatalf("ran %d times with .gitmodules, want 2", n())
	}
	if gate.Reusable(e, "g") {
		t.Fatal("Reusable with .gitmodules")
	}
}

// The evidence a reused PASS points to must outlive the pruning that the gates in between cause.
func TestReusedEvidenceSurvivesManyGates(t *testing.T) {
	c, n := counter(t)
	sc := fmt.Sprintf("  a: \"echo x >> %s\"\n", c)
	for i := 1; i <= 3; i++ {
		sc += fmt.Sprintf("  h%d: { run: \"true\", reuse: false }\n", i)
	}
	e, d := setup(t, sc, []string{"a"}, "")
	e.Cfg.Gates["h"] = config.Gate{Name: "h", Scripts: []string{"h1", "h2", "h3"}, Changes: "worktree"}
	first := gateRun(t, e)
	for i := 0; i < 15; i++ { // 4 runs each: 60 runs, past the limit of 50
		if _, err := gate.Run(context.Background(), e, "h"); err != nil {
			t.Fatal(err)
		}
	}
	des, _ := os.ReadDir(filepath.Join(d, ".agents", "run", "runs"))
	if len(des) > 55 {
		t.Fatalf("setup: %d runs on disk, pruning did not happen", len(des))
	}
	r := gateRun(t, e)
	if n() != 1 || r.Scripts[0].ReusedFrom != first.Scripts[0].ID {
		t.Fatalf("the PASS was not reused after 15 other gates (ran %d times, reused_from=%q)", n(), r.Scripts[0].ReusedFrom)
	}
	if _, err := evidence.Load(d, r.Scripts[0].ReusedFrom); err != nil {
		t.Fatalf("the evidence of the reused run is gone: %v", err)
	}
}

func TestReusableScopeSkip(t *testing.T) {
	sc := "  n: { run: \"true\", files: \"*.nomatch\" }\n  s: { run: \"true\", files: \"*.nomatch\", class: security }\n"
	e, _ := setup(t, sc, []string{"n"}, "")
	e.Cfg.Gates["gs"] = config.Gate{Name: "gs", Scripts: []string{"n", "s"}, Changes: "worktree"}
	if !gate.Reusable(e, "g") {
		t.Error("a non-security script with no files in scope would skip: the gate is reusable")
	}
	if gate.Reusable(e, "gs") {
		t.Error("a security script with no files in scope fails the gate: never reusable")
	}
}

func TestReusableFollowsStoredPasses(t *testing.T) {
	c, n := counter(t)
	e, d := setup(t, fmt.Sprintf("  a: \"echo x >> %s\"\n", c), []string{"a"}, "")
	if gate.Reusable(e, "g") {
		t.Fatal("reusable before any run")
	}
	gateRun(t, e)
	runs, _ := os.ReadDir(filepath.Join(d, ".agents", "run", "runs"))
	if !gate.Reusable(e, "g") {
		t.Fatal("not reusable after a PASS on an identical state")
	}
	after, _ := os.ReadDir(filepath.Join(d, ".agents", "run", "runs"))
	if len(after) != len(runs) || n() != 1 {
		t.Fatal("Reusable must not create evidence or run a script")
	}
	os.WriteFile(filepath.Join(d, "x.txt"), []byte("x\n"), 0o644)
	if gate.Reusable(e, "g") {
		t.Fatal("reusable after an edit")
	}
}

// A script gets the index bmax's own git calls use as BMAX_GIT_INDEX_FILE, absolute; GIT_INDEX_FILE itself stays
// stripped so that a git command a test runs elsewhere never writes into the index of the commit.
func TestScriptSeesBMAXGitIndexFile(t *testing.T) {
	c, _ := counter(t)
	e, d := setup(t, fmt.Sprintf("  a: \"printf '%%s\\\\n' \\\"$BMAX_GIT_INDEX_FILE\\\" \\\"${GIT_INDEX_FILE-unset}\\\" > %s\"\n", c), []string{"a"}, "")
	gateRun(t, e)
	b, _ := os.ReadFile(c)
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	want := filepath.Join(d, ".git", "index")
	if len(lines) != 2 || lines[0] != want || lines[1] != "unset" {
		t.Fatalf("the script saw %q; want BMAX_GIT_INDEX_FILE=%s and GIT_INDEX_FILE unset", lines, want)
	}
}

// A hook's GIT_INDEX_FILE (git commit -a hands over index.lock) is passed under the other name, made absolute.
func TestScriptSeesHookIndexAsBMAXGitIndexFile(t *testing.T) {
	c, _ := counter(t)
	e, d := setup(t, fmt.Sprintf("  a: \"printf '%%s\\\\n' \\\"$BMAX_GIT_INDEX_FILE\\\" \\\"${GIT_INDEX_FILE-unset}\\\" > %s\"\n", c), []string{"a"}, "")
	b, _ := os.ReadFile(filepath.Join(d, ".git", "index"))
	os.WriteFile(filepath.Join(d, ".git", "index.lock"), b, 0o644)
	t.Setenv("GIT_INDEX_FILE", ".git/index.lock") // relative, as a hook receives it
	gateRun(t, e)
	out, _ := os.ReadFile(c)
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	want := filepath.Join(d, ".git", "index.lock")
	if len(lines) != 2 || lines[0] != want || lines[1] != "unset" {
		t.Fatalf("the script saw %q; want BMAX_GIT_INDEX_FILE=%s and GIT_INDEX_FILE unset", lines, want)
	}
}

// When the hook's index is not the default one (git commit -a, git commit <paths>) the scripts may read an index the
// stored PASSes never saw: no lookup, no store, and a hook must not skip the gate.
func TestGateAltIndexNoLookupNoStore(t *testing.T) {
	c, n := counter(t)
	e, d := setup(t, fmt.Sprintf("  a: \"echo x >> %s\"\n", c), []string{"a"}, "")
	b, _ := os.ReadFile(filepath.Join(d, ".git", "index"))
	os.WriteFile(filepath.Join(d, ".git", "next-index.lock"), b, 0o644)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(d, ".git", "next-index.lock"))
	gateRun(t, e)
	r := gateRun(t, e)
	if n() != 2 || r.Scripts[0].ReusedFrom != "" || r.Scripts[0].ReuseKey != "" {
		t.Fatalf("with another index: ran %d times, reused_from=%q key=%q; want 2 runs and no key", n(), r.Scripts[0].ReusedFrom, r.Scripts[0].ReuseKey)
	}
	if got := reuseJSON(d); strings.Contains(got, `"script"`) {
		t.Fatalf("a gate under another index stored an entry:\n%s", got)
	}
	if gate.Reusable(e, "g") {
		t.Fatal("Reusable under another index")
	}
}

// A PASS stored under the default index is not served to a gate that runs under another one.
func TestGateAltIndexIgnoresStoredPass(t *testing.T) {
	c, n := counter(t)
	e, d := setup(t, fmt.Sprintf("  a: \"echo x >> %s\"\n", c), []string{"a"}, "")
	gateRun(t, e) // stored under the default index
	b, _ := os.ReadFile(filepath.Join(d, ".git", "index"))
	os.WriteFile(filepath.Join(d, ".git", "next-index.lock"), b, 0o644)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(d, ".git", "next-index.lock"))
	r := gateRun(t, e)
	if n() != 2 || r.Scripts[0].ReusedFrom != "" {
		t.Fatalf("a stored PASS was served under another index (ran %d times)", n())
	}
}

// GIT_INDEX_FILE naming the default index (a plain `git commit` exports it so) keeps reuse.
func TestGateDefaultIndexKeepsReuse(t *testing.T) {
	c, n := counter(t)
	e, _ := setup(t, fmt.Sprintf("  a: \"echo x >> %s\"\n", c), []string{"a"}, "")
	t.Setenv("GIT_INDEX_FILE", ".git/index")
	gateRun(t, e)
	r := gateRun(t, e)
	if n() != 1 || r.Scripts[0].ReusedFrom == "" {
		t.Fatalf("the default index disabled reuse (ran %d times)", n())
	}
}

// A failure on the state a PASS was stored for forgets that PASS: the next gate must not serve it.
func TestGateFreshFailForgetsPass(t *testing.T) {
	c, n := counter(t)
	marker := filepath.Join(t.TempDir(), "marker") // outside the repository: the key does not see it
	e, _ := setup(t, fmt.Sprintf("  a: %q\n", fmt.Sprintf("echo x >> %s; test ! -e %s", c, marker)), []string{"a"}, "")
	if r := gateRun(t, e); r.Status != result.Pass {
		t.Fatalf("setup: %s", r.Status)
	}
	os.WriteFile(marker, nil, 0o644)
	e.Fresh = true
	if r := gateRun(t, e); r.Status != result.Fail {
		t.Fatalf("--fresh: status %s, want fail", r.Status)
	}
	e.Fresh = false
	r := gateRun(t, e)
	if r.Status != result.Fail || r.Scripts[0].ReusedFrom != "" || n() != 3 {
		t.Fatalf("the PASS before the failure was served: status=%s reused_from=%q ran %d times", r.Status, r.Scripts[0].ReusedFrom, n())
	}
	if gate.Reusable(e, "g") {
		t.Fatal("Reusable after a failure")
	}
}

// A PASS that needed a retry on the same state says the earlier first-try PASS was luck: forget it too.
func TestRetriedPassForgetsPass(t *testing.T) {
	c, n := counter(t)
	d := t.TempDir()
	m1, m2 := filepath.Join(d, "m1"), filepath.Join(d, "m2")
	cmd := fmt.Sprintf("echo x >> %s; if [ -e %s ] && [ ! -e %s ]; then touch %s; exit 1; fi", c, m1, m2, m2)
	e, _ := setup(t, fmt.Sprintf("  a: { run: %q, retries: 1 }\n", cmd), []string{"a"}, "")
	if r := gateRun(t, e); r.Scripts[0].Attempts != 1 || r.Status != result.Pass {
		t.Fatalf("setup: attempts=%d status=%s", r.Scripts[0].Attempts, r.Status)
	}
	os.WriteFile(m1, nil, 0o644)
	e.Fresh = true
	if r := gateRun(t, e); r.Scripts[0].Attempts != 2 || r.Status != result.Pass {
		t.Fatalf("--fresh: attempts=%d status=%s, want a PASS on the second attempt", r.Scripts[0].Attempts, r.Status)
	}
	e.Fresh = false
	r := gateRun(t, e)
	if r.Scripts[0].ReusedFrom != "" || n() != 4 {
		t.Fatalf("the first-try PASS was served after a retried one: reused_from=%q ran %d times, want 4", r.Scripts[0].ReusedFrom, n())
	}
}
