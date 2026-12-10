package tree_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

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
	git(t, d, "add", "a.txt")
	git(t, d, "commit", "-q", "-m", "seed")
	return d
}

func TestFingerprintStable(t *testing.T) {
	d := repo(t)
	a, b := tree.Fingerprint(d), tree.Fingerprint(d)
	if a != b || a.Head == "" || a.DiffHash == "" {
		t.Fatalf("%+v vs %+v", a, b)
	}
}

func TestFingerprintTrackedEdit(t *testing.T) {
	d := repo(t)
	before := tree.Fingerprint(d)
	write(t, d, "a.txt", "two\n")
	after := tree.Fingerprint(d)
	if after.DiffHash == before.DiffHash || after.Head != before.Head {
		t.Fatalf("%+v -> %+v", before, after)
	}
}

func TestFingerprintUntracked(t *testing.T) {
	d := repo(t)
	before := tree.Fingerprint(d)
	write(t, d, "new.txt", "x\n")
	mid := tree.Fingerprint(d)
	write(t, d, "new.txt", "y\n")
	after := tree.Fingerprint(d)
	if mid.DiffHash == before.DiffHash {
		t.Fatal("untracked file did not change the hash")
	}
	if after.DiffHash == mid.DiffHash {
		t.Fatal("untracked file content change did not change the hash")
	}
}

func TestFingerprintIgnoresRunDir(t *testing.T) {
	d := repo(t)
	before := tree.Fingerprint(d)
	write(t, d, ".agents/run/runs/x/output.log", "hello\n")
	after := tree.Fingerprint(d)
	if after != before {
		t.Fatalf("%+v -> %+v", before, after)
	}
}

func TestFingerprintNoGit(t *testing.T) {
	d := t.TempDir()
	write(t, d, "f", "x")
	if got := tree.Fingerprint(d); got.Head != "" || got.DiffHash != "" {
		t.Fatalf("%+v", got)
	}
}

func TestFingerprintNoCommit(t *testing.T) {
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git(t, d, "init", "-q", ".")
	write(t, d, "a.txt", "one\n")
	git(t, d, "add", "a.txt")
	got := tree.Fingerprint(d)
	if got.Head != "" || got.DiffHash == "" {
		t.Fatalf("%+v", got)
	}
}

// A repository with no commit yet still has a state: the files in the index or untracked count as changed.
func TestCaptureUnbornHead(t *testing.T) {
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git(t, d, "init", "-q", ".")
	write(t, d, "new.txt", "x\n")
	st, err := tree.Capture(d, scope.Worktree, false)
	if err != nil {
		t.Fatal(err)
	}
	if st.Base != "" || st.Tree.Head != "" || st.Tree.DiffHash == "" || st.Index == "" {
		t.Fatalf("state = %+v", st)
	}
	if !reflect.DeepEqual(st.Changed, []string{"new.txt"}) {
		t.Fatalf("Changed = %v", st.Changed)
	}
}

func TestCaptureBases(t *testing.T) {
	d := repo(t)
	write(t, d, "a.txt", "two\n")
	write(t, d, "u.txt", "u\n")
	git(t, d, "add", "a.txt")
	head := tree.Fingerprint(d).Head
	wt, err := tree.Capture(d, scope.Worktree, false)
	if err != nil || wt.Base != head || !reflect.DeepEqual(wt.Changed, []string{"a.txt", "u.txt"}) {
		t.Fatalf("worktree: %+v %v", wt, err)
	}
	staged, err := tree.Capture(d, scope.Staged, false)
	if err != nil || !reflect.DeepEqual(staged.Changed, []string{"a.txt"}) {
		t.Fatalf("staged: %+v %v", staged, err)
	}
	all, err := tree.Capture(d, scope.Worktree, true)
	if err != nil || !reflect.DeepEqual(all.Changed, []string{"a.txt", "u.txt"}) {
		t.Fatalf("all: %+v %v", all, err)
	}
	if wt.Index == "" || wt.Status == "" || wt.Tree != tree.Fingerprint(d) {
		t.Fatalf("worktree state incomplete: %+v", wt)
	}
}

// Staging a file does not touch the work tree, but it changes what a scanner of the staged content sees: the
// index digest must move.
func TestCaptureIndexMovesWhenStaging(t *testing.T) {
	d := repo(t)
	write(t, d, "a.txt", "two\n")
	before, _ := tree.Capture(d, scope.Worktree, false)
	git(t, d, "add", "a.txt")
	after, _ := tree.Capture(d, scope.Worktree, false)
	if before.Index == after.Index {
		t.Fatal("index digest unchanged after git add")
	}
}

func TestCaptureOutsideRepository(t *testing.T) {
	d, _ := filepath.EvalSymlinks(t.TempDir())
	if _, err := tree.Capture(d, scope.Worktree, false); err == nil {
		t.Fatal("expected an error outside a git work tree")
	}
}

// Paths come from -z records, never from splitting on whitespace.
func TestStatusDiffOddPaths(t *testing.T) {
	d := repo(t)
	before, err := tree.Status(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a b.txt", "quo\"te.txt", "ção.txt", "new\nline.txt"} {
		write(t, d, name, "x\n")
	}
	after, err := tree.Status(d)
	if err != nil {
		t.Fatal(err)
	}
	got := tree.StatusDiff(before, after)
	want := []string{"a b.txt", "new\nline.txt", "quo\"te.txt", "ção.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("StatusDiff = %q, want %q", got, want)
	}
	if again := tree.StatusDiff(after, after); len(again) != 0 {
		t.Fatalf("identical outputs differ: %q", again)
	}
}

func TestStatusDiffTrackedRenamedAndRemoved(t *testing.T) {
	d := repo(t)
	before, _ := tree.Status(d)
	write(t, d, "a.txt", "changed\n")
	mid, _ := tree.Status(d)
	if got := tree.StatusDiff(before, mid); !reflect.DeepEqual(got, []string{"a.txt"}) {
		t.Fatalf("edit: %q", got)
	}
	git(t, d, "checkout", "--", "a.txt")
	git(t, d, "mv", "a.txt", "b c.txt")
	after, _ := tree.Status(d)
	got := tree.StatusDiff(before, after)
	if !reflect.DeepEqual(got, []string{"b c.txt"}) {
		t.Fatalf("rename: %q", got)
	}
	if back := tree.StatusDiff(after, before); !strings.Contains(strings.Join(back, "|"), "b c.txt") {
		t.Fatalf("removal not reported: %q", back)
	}
}

func TestStatusIgnoresRunDir(t *testing.T) {
	d := repo(t)
	before, _ := tree.Status(d)
	write(t, d, ".agents/run/runs/x/output.log", "log\n")
	after, _ := tree.Status(d)
	if before != after {
		t.Fatalf("status changed by the evidence directory:\n%q\n%q", before, after)
	}
}

// The fingerprint must not depend on how the user configured git's diff: an external diff driver that prints a
// constant would make two different work trees hash alike.
func TestFingerprintIgnoresExternalDiff(t *testing.T) {
	d := repo(t)
	drv := filepath.Join(t.TempDir(), "drv.sh")
	if err := os.WriteFile(drv, []byte("#!/bin/sh\necho same\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, d, "config", "diff.external", drv)
	write(t, d, "a.txt", "two\n")
	a := tree.Fingerprint(d)
	write(t, d, "a.txt", "three\n")
	b := tree.Fingerprint(d)
	if a.DiffHash == b.DiffHash {
		t.Fatal("two different work trees gave one fingerprint under diff.external")
	}
}

// A textconv filter that prints a constant must not hide an edit either.
func TestFingerprintIgnoresTextconv(t *testing.T) {
	d := repo(t)
	drv := filepath.Join(t.TempDir(), "conv.sh")
	if err := os.WriteFile(drv, []byte("#!/bin/sh\necho same\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, d, ".gitattributes", "*.txt diff=const\n")
	git(t, d, "add", ".gitattributes")
	git(t, d, "commit", "-q", "-m", "attrs")
	git(t, d, "config", "diff.const.textconv", drv)
	write(t, d, "a.txt", "two\n")
	a := tree.Fingerprint(d)
	write(t, d, "a.txt", "three\n")
	if b := tree.Fingerprint(d); a.DiffHash == b.DiffHash {
		t.Fatal("two different work trees gave one fingerprint under a textconv filter")
	}
}

// Editing anything changes the fingerprint, including a file git was told to ignore changes of.
func TestFingerprintSeesSkipWorktreeAndAssumeUnchanged(t *testing.T) {
	for _, flag := range []string{"--skip-worktree", "--assume-unchanged"} {
		t.Run(flag, func(t *testing.T) {
			d := repo(t)
			git(t, d, "update-index", flag, "a.txt")
			before := tree.Fingerprint(d)
			if again := tree.Fingerprint(d); again != before {
				t.Fatal("not stable")
			}
			write(t, d, "a.txt", "edited\n")
			edited := tree.Fingerprint(d)
			if edited.DiffHash == before.DiffHash {
				t.Fatal("an edit of a file flagged " + flag + " did not change the fingerprint")
			}
			os.Remove(filepath.Join(d, "a.txt"))
			if gone := tree.Fingerprint(d); gone.DiffHash == edited.DiffHash || gone.DiffHash == before.DiffHash {
				t.Fatal("deleting a file flagged " + flag + " did not change the fingerprint")
			}
		})
	}
}

// With no commit yet the diff against HEAD does not exist: an edit of a file that is in the index must still show.
func TestFingerprintUnbornSeesWorktreeEditOfIndexedFile(t *testing.T) {
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git(t, d, "init", "-q", ".")
	write(t, d, "a.txt", "one\n")
	git(t, d, "add", "a.txt")
	before := tree.Fingerprint(d)
	write(t, d, "a.txt", "two\n")
	if after := tree.Fingerprint(d); after.DiffHash == before.DiffHash {
		t.Fatal("an unstaged edit of an indexed file did not change the fingerprint before the first commit")
	}
}
