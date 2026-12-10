// Package tree fingerprints the git work tree so that a stored result can be
// compared with the current state without re-running anything.
package tree

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/aether-labs-org/plugins/cli/bmax/internal/result"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/scope"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/trace"
)

const runPrefix = ".agents/run/"

func git(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-c", "core.quotepath=off"}, args...)...)
	cmd.Dir = root
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	return out.Bytes(), err
}

// diffFlags make a diff independent of the user's git configuration: no external diff driver, no textconv filter, no
// colour. The bytes are what hashes into the fingerprint.
var diffFlags = []string{"--binary", "--no-ext-diff", "--no-textconv", "--no-color"}

// Fingerprint returns HEAD and a hash of the uncommitted state: the diff
// against HEAD (or, before the first commit, the index and the index against the work tree) plus the content hash
// of every untracked file, and of every file git was told not to look at (skip-worktree, assume-unchanged), whose
// edits no diff shows. Paths under .agents/run/ (the evidence) are excluded.
// Outside a git work tree both fields are empty.
func Fingerprint(root string) result.Tree {
	var t result.Tree
	if out, err := git(root, "rev-parse", "--is-inside-work-tree"); err != nil || strings.TrimSpace(string(out)) != "true" {
		return t
	}
	exclude := []string{"--", ".", ":(exclude).agents/run"}
	h := sha256.New()
	if out, err := git(root, "rev-parse", "-q", "--verify", "HEAD"); err == nil {
		t.Head = strings.TrimSpace(string(out))
		diff, _ := git(root, append(append([]string{"diff", "HEAD"}, diffFlags...), exclude...)...)
		h.Write(diff)
	} else {
		diff, _ := git(root, append(append([]string{"diff", "--cached"}, diffFlags...), exclude...)...)
		h.Write(diff)
		// no HEAD to compare with: the index against the work tree is what an edit of an added file changes
		wt, _ := git(root, append(append([]string{"diff"}, diffFlags...), exclude...)...)
		h.Write([]byte("\x00worktree\x00"))
		h.Write(wt)
	}

	// One listing gives both the untracked files ('?') and the tracked ones git does not look at: 'S' (skip-worktree)
	// and a lower-case tag (assume-unchanged).
	if out, err := git(root, "ls-files", "-v", "-z", "--cached", "--others", "--exclude-standard"); err == nil {
		var paths, hidden []string
		for _, rec := range strings.Split(string(out), "\x00") {
			if len(rec) < 3 {
				continue
			}
			tag, p := rec[0], rec[2:]
			switch {
			case strings.HasPrefix(p, runPrefix):
			case tag == '?':
				paths = append(paths, p)
			case tag == 'S' || (tag >= 'a' && tag <= 'z'):
				hidden = append(hidden, p)
			}
		}
		sort.Strings(paths)
		defer trace.Span("fingerprint.hashObjects")(fmt.Sprint(len(paths), " untracked"))
		sums := hashObjects(root, paths)
		for i, p := range paths {
			h.Write([]byte(p))
			h.Write([]byte{0})
			h.Write([]byte(sums[i]))
			h.Write([]byte{'\n'})
		}
		if len(hidden) > 0 {
			sort.Strings(hidden)
			// a path that is not there (a sparse checkout) hashes empty without a process of its own
			var present []string
			for _, p := range hidden {
				if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p))); err == nil {
					present = append(present, p)
				}
			}
			byPath := map[string]string{}
			for i, sum := range hashObjects(root, present) {
				byPath[present[i]] = sum
			}
			for _, p := range hidden {
				h.Write([]byte("\x00hidden\x00"))
				h.Write([]byte(p))
				h.Write([]byte{0})
				h.Write([]byte(byPath[p]))
				h.Write([]byte{'\n'})
			}
		}
	}
	t.DiffHash = hex.EncodeToString(h.Sum(nil))
	return t
}

// hashObjects returns the git blob id of each path, in order: one `git hash-object --stdin-paths` for all of them
// (one process, whatever the number of untracked files). A path git cannot take on a line (a newline in the name)
// or a batch that fails (an unreadable file) falls back to one process per path, where an unreadable file gets an
// empty id, as before.
func hashObjects(root string, paths []string) []string {
	sums := make([]string, len(paths))
	var batch []int
	var in bytes.Buffer
	for i, p := range paths {
		if strings.ContainsAny(p, "\n\r") {
			continue
		}
		batch = append(batch, i)
		in.WriteString(p)
		in.WriteByte('\n')
	}
	ok := false
	if len(batch) > 0 {
		cmd := exec.Command("git", "hash-object", "--stdin-paths")
		cmd.Dir = root
		cmd.Stdin = &in
		var out bytes.Buffer
		cmd.Stdout = &out
		if cmd.Run() == nil {
			lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
			if len(lines) == len(batch) {
				for k, i := range batch {
					sums[i] = strings.TrimSpace(lines[k])
				}
				ok = true
			}
		}
	}
	for i, p := range paths {
		if ok && sums[i] != "" {
			continue
		}
		sum, _ := git(root, "hash-object", "--", p) // unreadable file: empty hash
		sums[i] = strings.TrimSpace(string(sum))
	}
	return sums
}

// State is the git state a gate starts from, captured once and handed to every script of the gate.
type State struct {
	Tree  result.Tree // Fingerprint(root)
	Index string      // hex sha256 of `git ls-files -s -z`
	Base  string      // the commit the changes are measured against: HEAD for worktree and staged, the branch base for branch; "" when unborn
	// BranchBase is what builtins compare with in every gate (scope.BranchBase: BMAX_GUARD_BASE, else the
	// merge-base with origin/HEAD, else HEAD); "" when unborn.
	BranchBase string
	Changed    []string // scope.Changed(root, b), or scope.Candidates(root) when all
	Status     string   // Status(root)
	// IndexFile is the absolute path of the index bmax's own git calls read: the hook's GIT_INDEX_FILE when set
	// (git commit -a hands over index.lock), else the default index of this work tree. AltIndex is true when the
	// hook's index is not the default one: a PASS keyed by this state says nothing about what the default index
	// holds, and the other way round.
	IndexFile string
	AltIndex  bool
}

// IndexFile returns the absolute path of the index bmax's git calls use under root, and whether it is not the
// default index. GIT_INDEX_FILE (a git hook exports it) wins, made absolute against root; otherwise the default is
// `git rev-parse --git-path index`, which is per work tree for a linked work tree.
func IndexFile(root string) (path string, alt bool) {
	def := defaultIndex(root)
	env := os.Getenv("GIT_INDEX_FILE")
	if env == "" {
		return def, false
	}
	if !filepath.IsAbs(env) {
		env = filepath.Join(root, env)
	}
	env = filepath.Clean(env)
	return env, !sameFile(env, def)
}

// defaultIndex asks git for the index without the hook's GIT_INDEX_FILE (git would echo it back).
func defaultIndex(root string) string {
	cmd := exec.Command("git", "rev-parse", "--git-path", "index")
	cmd.Dir = root
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GIT_INDEX_FILE=") {
			cmd.Env = append(cmd.Env, e)
		}
	}
	out, err := cmd.Output()
	p := strings.TrimRight(string(out), "\r\n")
	if err != nil || p == "" {
		return filepath.Join(root, ".git", "index")
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(root, p)
	}
	return filepath.Clean(p)
}

// sameFile compares two paths, resolving symbolic links of their directories (a temporary directory may be a link).
func sameFile(a, b string) bool {
	if a == b {
		return true
	}
	resolve := func(p string) string {
		if d, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
			return filepath.Join(d, filepath.Base(p))
		}
		return p
	}
	return resolve(a) == resolve(b)
}

// Capture reads the state of the work tree under root. All of its git work happens here, once: a gate filters
// Changed per script instead of asking git again. On an error the fields read so far are still set; outside a
// git work tree the error says so.
func Capture(root string, b scope.Base, all bool) (State, error) {
	defer trace.Span("capture")()
	var st State
	st.Tree = Fingerprint(root)
	if st.Tree.DiffHash == "" {
		return st, fmt.Errorf("%s is not inside a git work tree", root)
	}
	idx, err := git(root, "ls-files", "-s", "-z")
	if err != nil {
		return st, fmt.Errorf("git ls-files -s: %w", err)
	}
	sum := sha256.Sum256(idx)
	st.Index = hex.EncodeToString(sum[:])
	if st.BranchBase, err = scope.BranchBase(root); err != nil {
		return st, err
	}
	switch b {
	case scope.Branch:
		st.Base = st.BranchBase
	default:
		st.Base = st.Tree.Head
	}
	if all {
		st.Changed, err = scope.Candidates(root)
	} else {
		st.Changed, err = scope.Changed(root, b)
	}
	if err != nil {
		return st, err
	}
	if st.Status, err = Status(root); err != nil {
		return st, err
	}
	st.IndexFile, st.AltIndex = IndexFile(root)
	return st, nil
}

// Status is `git status --porcelain=v2 -z --untracked-files=all`, without the evidence directory: a compact,
// path-keyed view of what differs from HEAD, cheap enough to take after every script.
func Status(root string) (string, error) {
	out, err := git(root, "status", "--porcelain=v2", "-z", "--untracked-files=all", "--", ".", ":(exclude).agents/run")
	if err != nil {
		return "", fmt.Errorf("git status: %w", err)
	}
	return string(out), nil
}

// StatusDiff returns the sorted paths whose entry differs between two Status outputs: added, removed or changed.
func StatusDiff(before, after string) []string {
	a, b := statusEntries(before), statusEntries(after)
	var out []string
	for p, v := range a {
		if w, ok := b[p]; !ok || w != v {
			out = append(out, p)
		}
	}
	for p := range b {
		if _, ok := a[p]; !ok {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// statusEntries maps each path of a -z porcelain v2 output to its record. Records end in NUL, and a renamed or
// copied one (type 2) is followed by one more NUL-terminated field holding the original path; the path itself is
// never split on whitespace, so names with spaces, quotes or newlines survive.
func statusEntries(s string) map[string]string {
	m := map[string]string{}
	recs := strings.Split(s, "\x00")
	for i := 0; i < len(recs); i++ {
		r := recs[i]
		if len(r) < 3 {
			continue
		}
		switch r[0] {
		case '1': // 1 XY sub mH mI mW hH hI path
			if f := strings.SplitN(r, " ", 9); len(f) == 9 {
				m[f[8]] = r
			}
		case '2': // 2 XY sub mH mI mW hH hI Xscore path, then the original path
			if f := strings.SplitN(r, " ", 10); len(f) == 10 {
				orig := ""
				if i+1 < len(recs) {
					orig = recs[i+1]
					i++
				}
				m[f[9]] = r + "\x00" + orig
			}
		case 'u': // u XY sub m1 m2 m3 mW h1 h2 h3 path
			if f := strings.SplitN(r, " ", 11); len(f) == 11 {
				m[f[10]] = r
			}
		case '?', '!':
			m[r[2:]] = r[:1]
		}
	}
	return m
}
