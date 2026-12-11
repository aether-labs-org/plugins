package tree_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/aether-labs-org/plugins/cli/bmax/internal/scope"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/tree"
)

// gitLog puts a git shim first on PATH that logs the subcommand of every invocation (the first argument that is not
// an option or the value of -c), and returns a func that reads and resets the log.
func gitLog(t *testing.T) func() []string {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	shim := fmt.Sprintf(`#!/bin/sh
skip=0
for a in "$@"; do
  if [ "$skip" = 1 ]; then skip=0; continue; fi
  case "$a" in -c) skip=1 ;; -*) ;; *) echo "$a" >> %q; break ;; esac
done
exec %q "$@"
`, log, real)
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() []string {
		b, _ := os.ReadFile(log)
		os.Remove(log)
		return strings.Fields(string(b))
	}
}

func count(calls []string, sub string) int {
	n := 0
	for _, c := range calls {
		if c == sub {
			n++
		}
	}
	return n
}

// busy builds a tree with every kind of change: staged, unstaged, both, staged deletion, work-tree deletion,
// staged rename, untracked (also in a new directory and with a space in its name), and a mode change.
func busy(t *testing.T, d string) {
	t.Helper()
	for _, f := range []string{"b.txt", "c.txt", "d.txt", "e.txt", "f.txt", "g.sh"} {
		write(t, d, f, f+"\n")
	}
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "more")
	write(t, d, "a.txt", "staged\n")
	git(t, d, "add", "a.txt")
	write(t, d, "b.txt", "unstaged\n")
	write(t, d, "c.txt", "staged\n")
	git(t, d, "add", "c.txt")
	write(t, d, "c.txt", "then unstaged\n")
	git(t, d, "rm", "-q", "d.txt")
	if err := os.Remove(filepath.Join(d, "e.txt")); err != nil {
		t.Fatal(err)
	}
	git(t, d, "mv", "f.txt", "f moved.txt")
	if err := os.Chmod(filepath.Join(d, "g.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, d, "new.txt", "n\n")
	write(t, d, "dir/with space.txt", "s\n")
}

// The changed files of a capture come from one git status; they must be the files scope.Changed lists with its own
// diff and ls-files passes, for every base.
func TestCaptureChangedMatchesScope(t *testing.T) {
	d := repo(t)
	busy(t, d)
	for _, b := range []scope.Base{scope.Worktree, scope.Staged, scope.Branch} {
		want, err := scope.Changed(d, b)
		if err != nil {
			t.Fatal(err)
		}
		st, err := tree.Capture(d, b, false)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(st.Changed, want) {
			t.Errorf("%s: Capture %q, scope.Changed %q", b, st.Changed, want)
		}
	}
}

// With a branch base behind HEAD, the files committed since the base count too.
func TestCaptureChangedMatchesScopeOnABranch(t *testing.T) {
	d := repo(t)
	git(t, d, "update-ref", "refs/remotes/origin/HEAD", "HEAD")
	write(t, d, "committed.txt", "c\n")
	write(t, d, "gone.txt", "g\n")
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "on the branch")
	git(t, d, "rm", "-q", "gone.txt")
	git(t, d, "commit", "-q", "-m", "drop")
	busy(t, d)
	want, err := scope.Changed(d, scope.Branch)
	if err != nil {
		t.Fatal(err)
	}
	st, err := tree.Capture(d, scope.Branch, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(st.Changed, want) {
		t.Fatalf("branch: Capture %q, scope.Changed %q", st.Changed, want)
	}
	if !strings.Contains(strings.Join(st.Changed, "|"), "committed.txt") {
		t.Fatalf("a file committed since the base is missing: %q", st.Changed)
	}
}

func TestCaptureChangedMatchesScopeUnborn(t *testing.T) {
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git(t, d, "init", "-q", ".")
	write(t, d, "staged.txt", "s\n")
	write(t, d, "edited.txt", "e\n")
	git(t, d, "add", "staged.txt", "edited.txt")
	write(t, d, "edited.txt", "e2\n")
	write(t, d, "untracked.txt", "u\n")
	for _, b := range []scope.Base{scope.Worktree, scope.Staged, scope.Branch} {
		want, err := scope.Changed(d, b)
		if err != nil {
			t.Fatal(err)
		}
		st, err := tree.Capture(d, b, false)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(st.Changed, want) {
			t.Errorf("%s: Capture %q, scope.Changed %q", b, st.Changed, want)
		}
	}
}

// A capture reads the work tree once: one git status, no diff against HEAD, no second listing of untracked files.
func TestCaptureReadsWorkTreeOnce(t *testing.T) {
	d := repo(t)
	busy(t, d)
	calls := gitLog(t)
	for _, b := range []scope.Base{scope.Worktree, scope.Staged} {
		if _, err := tree.Capture(d, b, false); err != nil {
			t.Fatal(err)
		}
		got := calls()
		if count(got, "status") != 1 || count(got, "diff") != 0 || len(got) > 5 {
			t.Errorf("%s: git calls %q; want one status, no diff, at most 5 processes", b, got)
		}
	}
}

// Every kind of change moves the state: the digest (content, mode, staging of a deletion) or the index digest.
func TestFingerprintMovesOnEveryChange(t *testing.T) {
	d := repo(t)
	busy(t, d)
	type key struct{ tree, index string }
	snap := func() key {
		st, err := tree.Capture(d, scope.Worktree, false)
		if err != nil {
			t.Fatal(err)
		}
		return key{st.Tree.Head + st.Tree.DiffHash, st.Index}
	}
	seen := map[key]string{snap(): "start"}
	steps := []struct {
		name string
		do   func()
	}{
		{"edit an unstaged file again", func() { write(t, d, "b.txt", "unstaged twice\n") }},
		{"edit a staged-and-unstaged file again", func() { write(t, d, "c.txt", "third\n") }},
		{"edit an untracked file", func() { write(t, d, "new.txt", "n2\n") }},
		{"stage the untracked file", func() { git(t, d, "add", "new.txt") }},
		{"edit the staged new file in the work tree", func() { write(t, d, "new.txt", "n3\n") }},
		{"chmod back", func() { _ = os.Chmod(filepath.Join(d, "g.sh"), 0o644) }},
		{"restore the deleted file", func() { write(t, d, "e.txt", "e.txt\n") }},
		{"commit", func() { git(t, d, "commit", "-q", "-m", "c") }},
	}
	for _, s := range steps {
		s.do()
		k := snap()
		if prev, dup := seen[k]; dup {
			t.Fatalf("%q left the state equal to the one after %q", s.name, prev)
		}
		seen[k] = s.name
	}
}

// One unreadable file among many must cost one more git process, not one per file, and must not blank the
// hashes of the others: an edit of another untracked file still moves the digest.
func TestHashResumesAfterUnreadableFile(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
	d := repo(t)
	for i := 0; i < 40; i++ {
		write(t, d, fmt.Sprintf("gen/f%02d.txt", i), fmt.Sprintf("content %d\n", i))
	}
	locked := filepath.Join(d, "gen/f20.txt")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o644) })
	calls := gitLog(t)
	before := tree.Fingerprint(d)
	if n := count(calls(), "hash-object"); n > 2 {
		t.Fatalf("%d hash-object processes for one unreadable file among 40; want at most 2", n)
	}
	write(t, d, "gen/f35.txt", "edited\n")
	if after := tree.Fingerprint(d); after == before {
		t.Fatal("an edit after the unreadable file did not move the digest")
	}
}

// An untracked nested repository is listed as a directory ("dir/"): it must not break the batch either.
func TestHashSkipsNestedRepository(t *testing.T) {
	d := repo(t)
	inner := filepath.Join(d, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, inner, "init", "-q", ".")
	for i := 0; i < 20; i++ {
		write(t, d, fmt.Sprintf("u%02d.txt", i), "u\n")
	}
	calls := gitLog(t)
	if fp := tree.Fingerprint(d); fp.DiffHash == "" {
		t.Fatal("no fingerprint")
	}
	if n := count(calls(), "hash-object"); n != 1 {
		t.Fatalf("%d hash-object processes; want 1", n)
	}
}

// The state must not depend on how git abbreviates object names. With core.abbrev=auto the length grows with the
// number of objects, and jumps when `git gc --auto` packs loose objects (measured: 7 to 8 hex digits after a commit of
// 50 000 files); a key built from `git diff` text then moved with no change to any file, and every stored PASS was lost.
func TestFingerprintIndependentOfAbbreviation(t *testing.T) {
	d := repo(t)
	write(t, d, "a.txt", "changed\n")
	write(t, d, "new.txt", "n\n")
	git(t, d, "config", "core.abbrev", "7")
	short := tree.Fingerprint(d)
	git(t, d, "config", "core.abbrev", "12")
	if long := tree.Fingerprint(d); long != short {
		t.Fatalf("the fingerprint moved with core.abbrev: %+v, then %+v", short, long)
	}
}

// gitMay runs git and returns its error: a merge that stops on a conflict is the point of some tests.
func gitMay(t *testing.T, dir string, args ...string) error {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.email=t@t", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	return cmd.Run()
}

// moves fails the test unless change() moves the digest.
func moves(t *testing.T, d, what string, change func()) {
	t.Helper()
	before := tree.Fingerprint(d)
	change()
	if after := tree.Fingerprint(d); after == before {
		t.Fatalf("%s did not move the digest", what)
	}
}

// A modify/delete conflict ("u UD", deleted by them) keeps our version in the work tree: editing it is a change.
func TestFingerprintSeesEditOfConflictedFileDeletedByThem(t *testing.T) {
	d := repo(t)
	git(t, d, "checkout", "-q", "-b", "side")
	git(t, d, "rm", "-q", "a.txt")
	git(t, d, "commit", "-q", "-m", "delete on side")
	git(t, d, "checkout", "-q", "-")
	write(t, d, "a.txt", "ours\n")
	git(t, d, "commit", "-q", "-am", "modify on main")
	if gitMay(t, d, "merge", "-q", "side") == nil {
		t.Fatal("the merge did not stop on the modify/delete conflict")
	}
	st, _ := tree.Status(d)
	if !strings.Contains(st, "u UD ") {
		t.Fatalf("not the conflict under test: %q", st)
	}
	moves(t, d, "editing a file deleted by them", func() { write(t, d, "a.txt", "ours, then broken\n") })
}

// A symlink is its target text, not the content it points to: git stores the text.
func TestFingerprintSeesSymlinkRetarget(t *testing.T) {
	d := repo(t)
	write(t, d, "t1", "same\n")
	write(t, d, "t2", "same\n")
	if err := os.Symlink("build/v1", filepath.Join(d, "current")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if err := os.Symlink("t1", filepath.Join(d, "same")); err != nil {
		t.Fatal(err)
	}
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "links")
	relink := func(name, target string) func() {
		return func() {
			p := filepath.Join(d, name)
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, p); err != nil {
				t.Fatal(err)
			}
		}
	}
	relink("current", "build/v2")() // a tracked link, modified: the record is there from now on
	moves(t, d, "retargeting a dangling tracked link", relink("current", "build/v3"))
	relink("same", "t2")()
	moves(t, d, "retargeting a tracked link between equal files", relink("same", "t1x"))
	if err := os.Symlink("nowhere", filepath.Join(d, "untracked-link")); err != nil {
		t.Fatal(err)
	}
	moves(t, d, "retargeting an untracked link", relink("untracked-link", "elsewhere"))
}

// git hash-object --stdin-paths unquotes a line that starts with a double quote: such a name must not be hashed
// as another file, nor stop the batch.
func TestFingerprintSeesFilesNamedWithAQuote(t *testing.T) {
	d := repo(t)
	write(t, d, `"a.txt"`, "quoted\n")
	write(t, d, `"x.txt`, "half quoted\n")
	moves(t, d, `editing "a.txt"`, func() { write(t, d, `"a.txt"`, "quoted, edited\n") })
	moves(t, d, `editing "x.txt`, func() { write(t, d, `"x.txt`, "half quoted, edited\n") })
}

// A change staged and then undone in the work tree leaves the file equal to HEAD: not changed for the worktree
// and branch bases, as scope.Changed says; still changed for the staged base.
func TestCaptureChangedSkipsWorkTreeEqualToHead(t *testing.T) {
	d := repo(t)
	write(t, d, "a.txt", "staged\n")
	git(t, d, "add", "a.txt")
	write(t, d, "a.txt", "one\n") // back to HEAD's content
	for _, b := range []scope.Base{scope.Worktree, scope.Staged, scope.Branch} {
		want, err := scope.Changed(d, b)
		if err != nil {
			t.Fatal(err)
		}
		st, err := tree.Capture(d, b, false)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(st.Changed, want) {
			t.Errorf("%s: Capture %q, scope.Changed %q", b, st.Changed, want)
		}
	}
}

// A submodule whose only change is an untracked file in it is not a changed file (git diff does not list it).
func TestCaptureChangedSkipsSubmoduleWithOnlyUntrackedFiles(t *testing.T) {
	d := repo(t)
	inner := filepath.Join(d, "sm")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, inner, "init", "-q", ".")
	write(t, inner, "f.txt", "f\n")
	git(t, inner, "add", "f.txt")
	git(t, inner, "commit", "-q", "-m", "inner")
	git(t, d, "add", "sm")
	git(t, d, "commit", "-q", "-m", "gitlink")
	write(t, inner, "untracked.txt", "u\n")
	st, _ := tree.Status(d)
	if !strings.Contains(st, " S..U ") {
		t.Fatalf("not the submodule state under test: %q", st)
	}
	same := func(state string) {
		t.Helper()
		want, err := scope.Changed(d, scope.Worktree)
		if err != nil {
			t.Fatal(err)
		}
		got, err := tree.Capture(d, scope.Worktree, false)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.Changed, want) {
			t.Fatalf("%s: Capture %q, scope.Changed %q", state, got.Changed, want)
		}
	}
	same("untracked file in the submodule")
	write(t, inner, "f.txt", "edited\n")
	same("tracked file of the submodule edited")
	git(t, inner, "commit", "-q", "-am", "moved")
	same("submodule commit moved")
}

// BMAX_GUARD_BASE on an orphan branch (no HEAD yet): the branch base still gives a changed-file list.
func TestCaptureBranchBaseWithUnbornHead(t *testing.T) {
	d := repo(t)
	base := strings.TrimSpace(tree.Fingerprint(d).Head)
	git(t, d, "checkout", "-q", "--orphan", "fresh")
	write(t, d, "new.txt", "n\n")
	t.Setenv("BMAX_GUARD_BASE", base)
	want, err := scope.Changed(d, scope.Branch)
	if err != nil {
		t.Fatal(err)
	}
	got, err := tree.Capture(d, scope.Branch, false)
	if err != nil {
		t.Fatalf("Capture failed where scope.Changed did not: %v", err)
	}
	if !reflect.DeepEqual(got.Changed, want) {
		t.Fatalf("Capture %q, scope.Changed %q", got.Changed, want)
	}
}

// The check after each script compares Status() with the status of the capture: they must be the same bytes for
// the same tree, renames and conflicts included.
func TestStatusEqualsCaptureStatus(t *testing.T) {
	d := repo(t)
	write(t, d, "b.txt", "b\n")
	git(t, d, "add", "b.txt")
	git(t, d, "commit", "-q", "-m", "b")
	git(t, d, "checkout", "-q", "-b", "side")
	write(t, d, "a.txt", "theirs\n")
	git(t, d, "commit", "-q", "-am", "side")
	git(t, d, "checkout", "-q", "-")
	write(t, d, "a.txt", "ours\n")
	git(t, d, "commit", "-q", "-am", "main")
	_ = gitMay(t, d, "merge", "-q", "side") // a "u UU" conflict
	git(t, d, "mv", "b.txt", "c d.txt")     // a staged rename
	write(t, d, "u.txt", "u\n")
	st, err := tree.Capture(d, scope.Worktree, false)
	if err != nil {
		t.Fatal(err)
	}
	status, err := tree.Status(d)
	if err != nil {
		t.Fatal(err)
	}
	if status != st.Status || !strings.Contains(status, "u UU ") || !strings.Contains(status, "2 R. ") {
		t.Fatalf("Status %q\nCapture %q", status, st.Status)
	}
}

// The deleted paths of a capture come from the same status (and, on a branch, the same diff) as the changed files;
// they must be the ones scope.ChangedAndDeleted finds with its own passes, for every base.
func TestCaptureDeletedMatchesScope(t *testing.T) {
	d := repo(t)
	write(t, d, "gone.txt", "g\n")
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "base")
	git(t, d, "update-ref", "refs/remotes/origin/HEAD", "HEAD")
	git(t, d, "rm", "-q", "gone.txt")
	git(t, d, "commit", "-q", "-m", "drop")
	busy(t, d)
	for _, b := range []scope.Base{scope.Worktree, scope.Staged, scope.Branch} {
		files, want, err := scope.ChangedAndDeleted(d, b)
		if err != nil {
			t.Fatal(err)
		}
		st, err := tree.Capture(d, b, false)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(st.Changed, files) {
			t.Errorf("%s: Capture changed %q, scope %q", b, st.Changed, files)
		}
		if len(want) == 0 {
			t.Errorf("%s: the tree deletes files, scope found none", b)
		}
		// on a branch the status also names the files added since the base and deleted again (one more path, as
		// with Changed); every other base must agree exactly
		if b == scope.Branch {
			for _, w := range want {
				if !strings.Contains("|"+strings.Join(st.Deleted, "|")+"|", "|"+w+"|") {
					t.Errorf("%s: Capture deleted %q misses %q", b, st.Deleted, w)
				}
			}
		} else if !reflect.DeepEqual(st.Deleted, want) {
			t.Errorf("%s: Capture deleted %q, scope %q", b, st.Deleted, want)
		}
	}
	st, _ := tree.Capture(d, scope.Branch, false)
	if got := strings.Join(st.Deleted, "|"); !strings.Contains(got, "gone.txt") || !strings.Contains(got, "f.txt") {
		t.Errorf("branch deletions %q: want gone.txt (committed since the base) and f.txt (renamed away)", got)
	}
}

// A rename that only the work tree made (git add -N on the new path) is no staged deletion: the commit still holds the
// original path. The work tree, though, removed it.
func TestWorktreeOnlyRenameIsNoStagedDeletion(t *testing.T) {
	d := repo(t)
	write(t, d, "old.txt", "one\ntwo\nthree\n")
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "old")
	if err := os.Rename(filepath.Join(d, "old.txt"), filepath.Join(d, "new.txt")); err != nil {
		t.Fatal(err)
	}
	git(t, d, "add", "-N", "new.txt")
	status := exec.Command("git", "status", "--porcelain=v2", "-z")
	status.Dir = d
	if out, err := status.Output(); err != nil || !strings.HasPrefix(string(out), "2 .R ") {
		t.Fatalf("setup: want a work-tree rename record, status %q (%v)", out, err)
	}
	for _, b := range []scope.Base{scope.Staged, scope.Worktree} {
		files, deleted, err := scope.ChangedAndDeleted(d, b)
		if err != nil {
			t.Fatal(err)
		}
		st, err := tree.Capture(d, b, false)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(st.Changed, files) || !reflect.DeepEqual(st.Deleted, deleted) {
			t.Errorf("%s: Capture %q / %q, scope %q / %q", b, st.Changed, st.Deleted, files, deleted)
		}
	}
	if st, _ := tree.Capture(d, scope.Worktree, false); strings.Join(st.Deleted, "|") != "old.txt" {
		t.Errorf("worktree deletions %q: want old.txt", st.Deleted)
	}
}

// A path deleted from the index and recreated, untracked, is not a staged change, and not a deletion either.
func TestStagedDeletionThatIsRecreatedIsNeither(t *testing.T) {
	d := repo(t)
	write(t, d, "x.txt", "1\n")
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "x")
	git(t, d, "rm", "-q", "--cached", "x.txt")
	st, err := tree.Capture(d, scope.Staged, false)
	if err != nil {
		t.Fatal(err)
	}
	files, deleted, _ := scope.ChangedAndDeleted(d, scope.Staged)
	if len(st.Changed)+len(st.Deleted)+len(files)+len(deleted) != 0 {
		t.Fatalf("Capture %q / %q, scope %q / %q: want none", st.Changed, st.Deleted, files, deleted)
	}
}
