// Package scope decides which files a script sees: the files changed relative
// to a base, the tracked files, glob matching and argument batching.
package scope

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/aether-labs-org/plugins/cli/bmax/internal/trace"
)

// Base is what a gate compares the work tree with.
type Base string

// The change bases of a gate.
const (
	Worktree Base = "worktree" // tracked diff against HEAD plus untracked files
	Staged   Base = "staged"   // files in the index
	Branch   Base = "branch"   // work tree against the branch base
)

func git(root string, args ...string) ([]byte, error) {
	defer trace.Span("git " + args[0])()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.Bytes(), nil
}

func split(b []byte) []string {
	var out []string
	for _, p := range bytes.Split(b, []byte{0}) {
		if len(p) > 0 {
			out = append(out, string(p))
		}
	}
	return out
}

func hasHead(root string) bool {
	_, err := git(root, "rev-parse", "-q", "--verify", "HEAD^{commit}")
	return err == nil
}

func normalize(files []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(files))
	for _, f := range files {
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

// existing keeps the paths that exist in the work tree (a staged file that was
// deleted again, or a submodule, is dropped).
func existing(root string, files []string) []string {
	out := files[:0]
	for _, f := range files {
		if _, err := os.Lstat(root + "/" + f); err == nil {
			out = append(out, f)
		}
	}
	return out
}

// Partition splits paths into those present in the work tree and those that are not (deleted), each sorted and
// without duplicates.
func Partition(root string, files []string) (present, deleted []string) {
	for _, f := range normalize(append([]string(nil), files...)) {
		if _, err := os.Lstat(root + "/" + f); err == nil {
			present = append(present, f)
		} else {
			deleted = append(deleted, f)
		}
	}
	return present, deleted
}

// Gone keeps the paths that are not in the work tree, sorted and without duplicates.
func Gone(root string, files []string) []string {
	_, deleted := Partition(root, files)
	return deleted
}

// Union is the sorted, duplicate-free union of two path lists.
func Union(a, b []string) []string {
	return normalize(append(append(make([]string, 0, len(a)+len(b)), a...), b...))
}

// SplitNameStatus reads the output of `git diff --name-status -z --no-renames`: the paths the diff reports as
// deleted, and every other path.
func SplitNameStatus(out []byte) (kept, deleted []string) {
	f := split(out)
	for i := 0; i+1 < len(f); i += 2 {
		if f[i] == "D" {
			deleted = append(deleted, f[i+1])
		} else {
			kept = append(kept, f[i+1])
		}
	}
	return kept, deleted
}

// Changed lists the files changed under b: repo-relative, slash-separated,
// sorted, without duplicates, without deleted files.
func Changed(root string, b Base) ([]string, error) {
	files, _, err := ChangedAndDeleted(root, b)
	return files, err
}

// ChangedAndDeleted is Changed plus the paths a change under b removed from the work tree (deleted, or renamed
// away), sorted and without duplicates. Both come from the same git calls: the diffs name the status of each path
// (--name-status) instead of dropping the deleted ones (--diff-filter=d).
func ChangedAndDeleted(root string, b Base) (files, deleted []string, err error) {
	var all, gone []string
	add := func(args ...string) error {
		out, err := git(root, args...)
		if err != nil {
			return err
		}
		all = append(all, split(out)...)
		return nil
	}
	diff := func(extra ...string) error {
		out, err := git(root, append([]string{"diff", "--name-status", "-z", "--no-renames"}, extra...)...)
		if err != nil {
			return err
		}
		kept, dels := SplitNameStatus(out)
		all, gone = append(all, kept...), append(gone, dels...)
		return nil
	}
	untracked := func() error { return add("ls-files", "-z", "--others", "--exclude-standard") }

	switch b {
	case Staged:
		if err := diff("--cached"); err != nil {
			return nil, nil, err
		}
	case Worktree, Branch:
		base := "HEAD"
		if b == Branch {
			bb, err := BranchBase(root)
			if err != nil {
				return nil, nil, err
			}
			base = bb
		}
		if base == "" || (base == "HEAD" && !hasHead(root)) {
			// unborn HEAD: everything in the index or untracked counts
			if err := add("ls-files", "-z", "--cached"); err != nil {
				return nil, nil, err
			}
		} else if err := diff(base); err != nil {
			return nil, nil, err
		}
		if err := untracked(); err != nil {
			return nil, nil, err
		}
	default:
		return nil, nil, fmt.Errorf("unknown change base %q", b)
	}
	files, missing := Partition(root, all)
	return files, Gone(root, append(missing, gone...)), nil
}

// BranchBase is the commit a branch gate compares with: BMAX_GUARD_BASE, else
// the merge-base of HEAD and origin/HEAD, else HEAD. An unborn HEAD returns ""
// and no error. BMAX_GUARD_BASE may be a ref (origin/main, a branch): it is returned as the commit it
// resolves to now, so a result keyed by it changes when the ref moves; a value that does not resolve is
// returned as it is (the guard then reports that it is not a commit).
func BranchBase(root string) (string, error) {
	if v := os.Getenv("BMAX_GUARD_BASE"); v != "" {
		return guardBase(root, v), nil
	}
	out, err := git(root, "rev-parse", "-q", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", nil // unborn HEAD
	}
	return BranchBaseAt(root, strings.TrimSpace(string(out)))
}

func guardBase(root, v string) string {
	if out, err := git(root, "rev-parse", "--verify", "--quiet", v+"^{commit}"); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return s
		}
	}
	return v
}

// BranchBaseAt is BranchBase when the caller already knows HEAD (the commit id, "" when unborn): it spares the
// processes that only find HEAD again.
func BranchBaseAt(root, head string) (string, error) {
	if v := os.Getenv("BMAX_GUARD_BASE"); v != "" {
		return guardBase(root, v), nil
	}
	if head == "" {
		return "", nil
	}
	if out, err := git(root, "merge-base", head, "refs/remotes/origin/HEAD"); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return s, nil
		}
	}
	return head, nil
}

// Clean keeps the paths that exist in the work tree, sorted and without duplicates: what Changed returns.
func Clean(root string, files []string) []string { return normalize(existing(root, files)) }

// Tracked lists every tracked file (git ls-files).
func Tracked(root string) ([]string, error) {
	out, err := git(root, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	return normalize(existing(root, split(out))), nil
}

// Candidates lists every file a rule may look at: tracked plus untracked
// not-ignored files (git ls-files --cached --others --exclude-standard).
func Candidates(root string) ([]string, error) {
	out, err := git(root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	return normalize(existing(root, split(out))), nil
}

// Git runs git in root and returns its stdout; for packages that need history.
func Git(root string, args ...string) ([]byte, error) { return git(root, args...) }

// GitAllowFail runs git and returns its stdout even when it exits non-zero
// (git merge-tree exits 1 on conflicts and still prints them).
func GitAllowFail(root string, args ...string) []byte {
	defer trace.Span("git " + args[0])()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	var out bytes.Buffer
	cmd.Stdout = &out
	_ = cmd.Run()
	return out.Bytes()
}
