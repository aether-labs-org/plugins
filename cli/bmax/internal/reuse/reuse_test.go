package reuse_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aether-labs-org/plugins/cli/bmax/internal/config"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/evidence"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/result"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/reuse"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/scope"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/tree"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.email=t@t", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func repo(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git(t, d, "init", "-q", ".")
	write(t, d, "a.txt", "one\n")
	write(t, d, ".gitignore", ".agents/run/\n")
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "seed")
	return d
}

func capture(t *testing.T, d string) tree.State {
	t.Helper()
	st, err := tree.Capture(d, scope.Worktree, false)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// clock fixes reuse.Now and returns a function that moves it.
func clock(t *testing.T) func(time.Duration) {
	t.Helper()
	cur := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	old := reuse.Now
	reuse.Now = func() time.Time { return cur }
	t.Cleanup(func() { reuse.Now = old })
	return func(d time.Duration) { cur = cur.Add(d) }
}

func script(run string) config.Script {
	return config.Script{ID: "s", Run: run, Timeout: 10 * time.Minute}
}

func key(st tree.State, s config.Script) string {
	return reuse.Key(st, scope.Worktree, false, "0.6.0", "s", s, nil)
}

func TestKeyStable(t *testing.T) {
	d := repo(t)
	if a, b := key(capture(t, d), script("true")), key(capture(t, d), script("true")); a == "" || a != b {
		t.Fatalf("keys %q %q", a, b)
	}
}

func TestKeyChangesWithStagedContent(t *testing.T) {
	d := repo(t)
	write(t, d, "a.txt", "two\n")
	before := key(capture(t, d), script("true"))
	git(t, d, "add", "a.txt") // the work tree is the same; the index is not
	if after := key(capture(t, d), script("true")); after == before {
		t.Fatal("staging a file left the key unchanged")
	}
}

func TestKeyChangesWithWorktreeAndHead(t *testing.T) {
	d := repo(t)
	k0 := key(capture(t, d), script("true"))
	write(t, d, "a.txt", "two\n")
	k1 := key(capture(t, d), script("true"))
	git(t, d, "commit", "-q", "-am", "next")
	k2 := key(capture(t, d), script("true"))
	if k0 == k1 || k1 == k2 || k0 == k2 {
		t.Fatalf("keys %s %s %s must differ (worktree edit, then a commit)", k0, k1, k2)
	}
}

func TestKeyChangesWithConfigVersionAndFiles(t *testing.T) {
	d := repo(t)
	st := capture(t, d)
	base := key(st, script("true"))
	if key(st, script("true && true")) == base {
		t.Error("another Run string, same key")
	}
	retries := script("true")
	retries.Retries = 1
	if key(st, retries) == base {
		t.Error("another retries value, same key")
	}
	if reuse.Key(st, scope.Worktree, false, "0.7.0", "s", script("true"), nil) == base {
		t.Error("another bmax version, same key")
	}
	if reuse.Key(st, scope.Staged, false, "0.6.0", "s", script("true"), nil) == base {
		t.Error("another change base, same key")
	}
	if reuse.Key(st, scope.Worktree, false, "0.6.0", "s", script("true"), []string{"a.txt"}) == base {
		t.Error("files passed to the script, same key")
	}
	if reuse.Key(st, scope.Worktree, false, "0.6.0", "t", script("true"), nil) == base {
		t.Error("another script id, same key")
	}
	// the order of the files does not matter
	a := reuse.Key(st, scope.Worktree, false, "0.6.0", "s", script("true"), []string{"b", "a"})
	b := reuse.Key(st, scope.Worktree, false, "0.6.0", "s", script("true"), []string{"a", "b"})
	if a != b {
		t.Error("the order of files changed the key")
	}
}

func TestKeyChangesWithRequiresBinary(t *testing.T) {
	d := repo(t)
	bin := t.TempDir()
	tool := filepath.Join(bin, "faketool")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	s := script("faketool")
	s.Requires = []string{"faketool"}
	st := capture(t, d)
	before := key(st, s)
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(tool, later, later); err != nil {
		t.Fatal(err)
	}
	if key(st, s) == before {
		t.Error("a new mtime of a required binary left the key unchanged")
	}
	if err := os.WriteFile(tool, []byte("#!/bin/sh\n# upgraded\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if key(st, s) == before {
		t.Error("a new size of a required binary left the key unchanged")
	}
	os.Remove(tool)
	if key(st, s) == before {
		t.Error("a missing required binary left the key unchanged")
	}
}

func TestKeyIgnoresDateWithoutExceptions(t *testing.T) {
	d := repo(t)
	step := clock(t)
	st := capture(t, d)
	a := key(st, script("true"))
	step(48 * time.Hour)
	if key(st, script("true")) != a {
		t.Fatal("the date moved a key of a script with no exceptions")
	}
}

func TestKeyChangesWithDateWithExceptions(t *testing.T) {
	d := repo(t)
	step := clock(t)
	s := script("true")
	s.Exceptions = []config.Exception{{Path: "a.txt", Until: "2026-12-31"}}
	st := capture(t, d)
	a := key(st, s)
	step(time.Hour) // same day
	if key(st, s) != a {
		t.Fatal("the key changed within the same day")
	}
	step(24 * time.Hour)
	if key(st, s) == a {
		t.Fatal("exceptions expire by date: the key must change with the day")
	}
}

func TestEnabledFalseWithGitmodules(t *testing.T) {
	d := repo(t)
	if !reuse.Enabled(d) {
		t.Fatal("disabled without .gitmodules")
	}
	write(t, d, ".gitmodules", "")
	if reuse.Enabled(d) {
		t.Fatal("enabled with .gitmodules")
	}
}

// mkRun writes the evidence of a run the way a script does and returns its result.
func mkRun(t *testing.T, root, id, scriptID, key string, status result.Status, attempts int, finished time.Time) result.Result {
	t.Helper()
	dir := filepath.Join(root, ".agents", "run", "runs", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	r := result.Result{ID: id, Script: scriptID, Status: status, Attempts: attempts, ReuseKey: key, FinishedAt: finished, Findings: []result.Finding{}}
	if err := (evidence.Run{Root: root, ID: id, Dir: dir}).WriteMeta(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func id(i int) string { return "20261209-10000" + string(rune('0'+i)) + "-00a" + string(rune('0'+i)) }

func TestLookupHitAndExpiry(t *testing.T) {
	d := repo(t)
	step := clock(t)
	r := mkRun(t, d, id(1), "s", "k1", result.Pass, 1, reuse.Now())
	if err := reuse.Store(d, "fast", []result.Result{r}); err != nil {
		t.Fatal(err)
	}
	step(23 * time.Hour)
	got, ok := reuse.Lookup(d, "k1", "s")
	if !ok || got.ReusedFrom != id(1) || got.Status != result.Pass {
		t.Fatalf("at T+23h: %+v ok=%v", got, ok)
	}
	if _, ok := reuse.Lookup(d, "other", "s"); ok {
		t.Error("another key hit")
	}
	if _, ok := reuse.Lookup(d, "k1", "other-script"); ok {
		t.Error("another script id hit")
	}
	step(time.Hour + time.Second)
	if _, ok := reuse.Lookup(d, "k1", "s"); ok {
		t.Fatal("an entry older than 24 hours was reused")
	}
}

func TestLookupFutureEntryMisses(t *testing.T) {
	d := repo(t)
	clock(t)
	r := mkRun(t, d, id(1), "s", "k1", result.Pass, 1, reuse.Now().Add(2*time.Minute))
	if err := reuse.Store(d, "fast", []result.Result{r}); err != nil {
		t.Fatal(err)
	}
	if _, ok := reuse.Lookup(d, "k1", "s"); ok {
		t.Fatal("an entry from the future (the clock moved back) was reused")
	}
	// a little skew is tolerated
	r2 := mkRun(t, d, id(2), "s", "k2", result.Pass, 1, reuse.Now().Add(30*time.Second))
	if err := reuse.Store(d, "fast", []result.Result{r2}); err != nil {
		t.Fatal(err)
	}
	if _, ok := reuse.Lookup(d, "k2", "s"); !ok {
		t.Fatal("30 seconds of clock skew should be tolerated")
	}
}

// The Stop hook reads reuse.json without the gate lock: a torn file is a miss, never a crash or a hit.
func TestLookupCorruptFileMisses(t *testing.T) {
	d := repo(t)
	clock(t)
	p := filepath.Join(d, ".agents", "run", "reuse.json")
	os.MkdirAll(filepath.Dir(p), 0o700)
	for _, content := range []string{`{"version":1,"entries":{`, ``, `null`, `[]`, `{"version":2,"entries":{}}`, "\x00\x01"} {
		os.WriteFile(p, []byte(content), 0o600)
		if _, ok := reuse.Lookup(d, "k1", "s"); ok {
			t.Fatalf("hit on corrupt file %q", content)
		}
		if reuse.Pinned(d) == nil {
			t.Fatalf("Pinned returned nil for %q", content)
		}
	}
	os.WriteFile(p, []byte(`{"version":1,"entries":{`), 0o600)
	r := mkRun(t, d, id(1), "s", "k1", result.Pass, 1, reuse.Now())
	if err := reuse.Store(d, "fast", []result.Result{r}); err != nil {
		t.Fatalf("Store over a corrupt file: %v", err)
	}
	if _, ok := reuse.Lookup(d, "k1", "s"); !ok {
		t.Fatal("Store did not rewrite a valid file")
	}
}

func TestLookupMissingRunMisses(t *testing.T) {
	d := repo(t)
	clock(t)
	r := mkRun(t, d, id(1), "s", "k1", result.Pass, 1, reuse.Now())
	reuse.Store(d, "fast", []result.Result{r})
	os.RemoveAll(filepath.Join(d, ".agents", "run", "runs", id(1)))
	if _, ok := reuse.Lookup(d, "k1", "s"); ok {
		t.Fatal("hit although the run directory is gone")
	}
}

// reuse.json alone is not proof: the run behind it must say pass, once, for this script and this key.
func TestLookupChecksTheRunMeta(t *testing.T) {
	d := repo(t)
	clock(t)
	r := mkRun(t, d, id(1), "s", "k1", result.Pass, 1, reuse.Now())
	reuse.Store(d, "fast", []result.Result{r})
	for name, meta := range map[string]result.Result{
		"failed":    {ID: id(1), Script: "s", Status: result.Fail, Attempts: 1, ReuseKey: "k1"},
		"retried":   {ID: id(1), Script: "s", Status: result.Pass, Attempts: 2, ReuseKey: "k1"},
		"other key": {ID: id(1), Script: "s", Status: result.Pass, Attempts: 1, ReuseKey: "k9"},
		"other id":  {ID: id(1), Script: "t", Status: result.Pass, Attempts: 1, ReuseKey: "k1"},
	} {
		dir := filepath.Join(d, ".agents", "run", "runs", id(1))
		if err := (evidence.Run{Root: d, ID: id(1), Dir: dir}).WriteMeta(meta); err != nil {
			t.Fatal(err)
		}
		if _, ok := reuse.Lookup(d, "k1", "s"); ok {
			t.Errorf("meta %s: hit", name)
		}
	}
}

func TestStoreSkipsRetriedFailedAndReused(t *testing.T) {
	d := repo(t)
	clock(t)
	now := reuse.Now()
	retried := mkRun(t, d, id(1), "a", "ka", result.Pass, 2, now)
	failed := mkRun(t, d, id(2), "b", "kb", result.Fail, 1, now)
	nokey := mkRun(t, d, id(3), "c", "", result.Pass, 1, now)
	reused := mkRun(t, d, id(4), "e", "ke", result.Pass, 1, now)
	reused.ReusedFrom = id(0)
	if err := reuse.Store(d, "fast", []result.Result{retried, failed, nokey, reused}); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"ka", "kb", "", "ke"} {
		if _, ok := reuse.Lookup(d, k, "a"); ok {
			t.Errorf("key %q stored", k)
		}
	}
	if len(reuse.Pinned(d)) != 0 {
		t.Errorf("pinned %v with nothing stored", reuse.Pinned(d))
	}
}

func TestStoreDropsExpiredAndGone(t *testing.T) {
	d := repo(t)
	step := clock(t)
	old := mkRun(t, d, id(1), "s", "old", result.Pass, 1, reuse.Now())
	gone := mkRun(t, d, id(2), "t", "gone", result.Pass, 1, reuse.Now())
	reuse.Store(d, "fast", []result.Result{old, gone})
	os.RemoveAll(filepath.Join(d, ".agents", "run", "runs", id(2)))
	step(25 * time.Hour)
	fresh := mkRun(t, d, id(3), "s", "fresh", result.Pass, 1, reuse.Now())
	if err := reuse.Store(d, "fast", []result.Result{fresh}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(d, ".agents", "run", "reuse.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{`"old"`, `"gone"`} {
		if strings.Contains(string(b), k) {
			t.Errorf("%s kept in reuse.json:\n%s", k, b)
		}
	}
	if !strings.Contains(string(b), `"fresh"`) {
		t.Errorf("fresh entry missing:\n%s", b)
	}
	// atomic write: no temp file left behind
	des, _ := os.ReadDir(filepath.Join(d, ".agents", "run"))
	for _, de := range des {
		if strings.Contains(de.Name(), "tmp") {
			t.Errorf("temp file left behind: %s", de.Name())
		}
	}
}

func TestPinnedNewestPerScriptAndGate(t *testing.T) {
	d := repo(t)
	step := clock(t)
	a1 := mkRun(t, d, id(1), "a", "k1", result.Pass, 1, reuse.Now())
	reuse.Store(d, "fast", []result.Result{a1})
	step(time.Hour)
	a2 := mkRun(t, d, id(2), "a", "k2", result.Pass, 1, reuse.Now()) // newer state of a in fast
	b1 := mkRun(t, d, id(3), "b", "k3", result.Pass, 1, reuse.Now())
	reuse.Store(d, "fast", []result.Result{a2, b1})
	a3 := mkRun(t, d, id(4), "a", "k4", result.Pass, 1, reuse.Now()) // the same script in another gate
	reuse.Store(d, "slow", []result.Result{a3})
	got := reuse.Pinned(d)
	want := map[string]bool{id(2): true, id(3): true, id(4): true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Pinned = %v, want %v", got, want)
	}
	step(24 * time.Hour) // everything but the entries of the last hour is out of the window
	if got := reuse.Pinned(d); len(got) != 3 {
		t.Fatalf("after 24h: %v", got)
	}
	step(2 * time.Hour)
	if got := reuse.Pinned(d); len(got) != 0 {
		t.Fatalf("expired entries still pinned: %v", got)
	}
}

// Builtins compare with the branch base (BMAX_GUARD_BASE, else the merge-base with origin/HEAD, else HEAD) in
// every gate, also where the gate's own changes are measured against HEAD: a guard PASS against one base says
// nothing about another.
func TestKeyBuiltinFollowsBranchBase(t *testing.T) {
	d := repo(t)
	first := capture(t, d)
	write(t, d, "b.txt", "two\n")
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "second")
	atHead := capture(t, d)
	t.Setenv("BMAX_GUARD_BASE", first.Tree.Head)
	atOlder := capture(t, d)
	guard := config.Script{ID: "guard", Builtin: "guard"}
	if key(atHead, guard) == key(atOlder, guard) {
		t.Fatal("a builtin's key must change with the branch base it compares with")
	}
	if run := script("true"); key(atHead, run) != key(atOlder, run) {
		t.Fatal("a command's key must not depend on the branch base")
	}
}

func TestForgetDropsFailedAndRetriedKeepsOthers(t *testing.T) {
	d := repo(t)
	clock(t)
	now := reuse.Now()
	var stored []result.Result
	for i, k := range []string{"ka", "kb", "kc", "kd"} {
		stored = append(stored, mkRun(t, d, id(i+1), string(rune('a'+i)), k, result.Pass, 1, now))
	}
	if err := reuse.Store(d, "fast", stored); err != nil {
		t.Fatal(err)
	}
	failed := mkRun(t, d, id(5), "a", "ka", result.Fail, 1, now)
	retried := mkRun(t, d, id(6), "b", "kb", result.Pass, 2, now)
	nokey := mkRun(t, d, id(7), "c", "", result.Fail, 1, now)
	reused := mkRun(t, d, id(8), "d", "kd", result.Pass, 1, now)
	reused.ReusedFrom = id(4)
	if err := reuse.Forget(d, []result.Result{failed, retried, nokey, reused}); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]bool{"ka": false, "kb": false, "kc": true, "kd": true} {
		if _, ok := reuse.Lookup(d, k, string(rune('a'+int(k[1]-'a')))); ok != want {
			t.Errorf("entry %s present=%v, want %v", k, ok, want)
		}
	}
	if err := reuse.Forget(d, nil); err != nil {
		t.Fatal(err)
	}
}

// BMAX_GUARD_BASE may name a branch or ref (origin/main): the key holds the commit it resolves to, so a fetch or a
// commit that moves it changes the key.
func TestKeyBuiltinFollowsMovedBaseRef(t *testing.T) {
	d := repo(t)
	git(t, d, "branch", "basebranch")
	t.Setenv("BMAX_GUARD_BASE", "basebranch")
	before := capture(t, d)
	write(t, d, "b.txt", "two\n")
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "second")
	git(t, d, "branch", "-f", "basebranch", "HEAD")
	after := capture(t, d)
	if before.BranchBase == "basebranch" || len(before.BranchBase) != 40 {
		t.Fatalf("BranchBase = %q, want the commit the ref resolves to", before.BranchBase)
	}
	guard := config.Script{ID: "guard", Builtin: "guard"}
	if key(before, guard) == key(after, guard) {
		t.Fatal("moving the base ref kept the builtin's key")
	}
}

// A value that is not a ref stays as it is: the guard then reports that it is not a commit.
func TestBranchBaseUnresolvableStaysRaw(t *testing.T) {
	d := repo(t)
	t.Setenv("BMAX_GUARD_BASE", "no-such-ref")
	if got, err := scope.BranchBase(d); err != nil || got != "no-such-ref" {
		t.Fatalf("BranchBase = %q, %v", got, err)
	}
}
