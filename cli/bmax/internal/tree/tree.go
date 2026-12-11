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
	defer trace.Span("git " + args[0])()
	cmd := exec.Command("git", append([]string{"-c", "core.quotepath=off"}, args...)...)
	cmd.Dir = root
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	return out.Bytes(), err
}

// statusArgs is the one status command of a capture and of the check after each script: porcelain v2 (stable,
// NUL-terminated), every untracked file, without the evidence directory. A staged rename is one record that names
// both paths, as the check after each script has always seen it. With branch it also prints HEAD's commit
// (# branch.oid), without counting commits ahead or behind.
func statusArgs(branch bool) []string {
	a := []string{"status", "--porcelain=v2", "-z", "--untracked-files=all"}
	if branch {
		a = append(a, "--branch", "--no-ahead-behind")
	}
	return append(a, "--", ".", ":(exclude)"+strings.TrimSuffix(runPrefix, "/"))
}

// statusRec is one record of a porcelain v2 status.
type statusRec struct {
	kind byte   // '1' ordinary change, '2' rename or copy (path is the new name), 'u' unmerged, '?' untracked
	x, y byte   // index and work-tree status, '.' when unchanged; '?' for an untracked file
	sub  string // "N..." for a file, "S<c><m><u>" for a submodule
	raw  string // the record as git printed it
	path string
	orig string // of a rename or copy: the original path
	// Of an ordinary change or a rename ('1', '2'): the mode in HEAD and in the work tree, and the blob id in HEAD.
	modeHead, modeWork, blobHead string
}

func parseRec(r string) (statusRec, bool) {
	rec := statusRec{kind: r[0], raw: r}
	n := 0
	switch r[0] {
	case '1':
		n = 9
	case '2':
		n = 10
	case 'u':
		n = 11
	case '?', '!':
		rec.x, rec.y, rec.sub, rec.path = '?', '?', "N...", r[2:]
		return rec, r[0] == '?'
	default:
		return rec, false
	}
	f := strings.SplitN(r, " ", n)
	if len(f) != n || len(f[1]) != 2 {
		return rec, false
	}
	rec.x, rec.y, rec.sub, rec.path = f[1][0], f[1][1], f[2], f[n-1]
	if rec.kind != 'u' { // 1 XY sub mH mI mW hH hI [score] path
		rec.modeHead, rec.modeWork, rec.blobHead = f[3], f[5], f[6]
	}
	return rec, true
}

// snapshot is one pass over the work tree. git status is the only command that reads every tracked file and walks
// the untracked ones; the index listing reads only the index; then one hash-object hashes the files whose content
// git does not hold: untracked, edited in the work tree, or hidden from git (skip-worktree, assume-unchanged).
type snapshot struct {
	head   string // HEAD's commit, "" before the first commit
	status string // the status records without the branch header: what Status returns for the same tree
	recs   []statusRec
	index  []byte            // git ls-files -s -v -z
	sums   map[string]string // the work-tree content of a path: its blob id, or "symlink <target>"
	digest string
}

func readSnapshot(root string) (snapshot, error) {
	var snap snapshot
	out, err := git(root, statusArgs(true)...)
	if err != nil {
		return snap, fmt.Errorf("%s is not inside a git work tree (git status: %v)", root, err)
	}
	var status strings.Builder
	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		r := fields[i]
		if len(r) < 3 {
			continue
		}
		if strings.HasPrefix(r, "# ") {
			if v, ok := strings.CutPrefix(r, "# branch.oid "); ok && v != "(initial)" {
				snap.head = v
			}
			continue
		}
		status.WriteString(r)
		status.WriteByte(0)
		rec, ok := parseRec(r)
		if r[0] == '2' && i+1 < len(fields) { // the original path follows a rename record
			i++
			status.WriteString(fields[i])
			status.WriteByte(0)
			rec.raw += "\x00" + fields[i]
			rec.orig = fields[i]
		}
		if ok {
			snap.recs = append(snap.recs, rec)
		}
	}
	snap.status = status.String()

	if snap.index, err = git(root, "ls-files", "-s", "-v", "-z"); err != nil {
		return snap, fmt.Errorf("git ls-files -s: %w", err)
	}
	// Hidden files: tag 'S' (skip-worktree) or a lower-case tag (assume-unchanged); git status does not look at them.
	var hidden []string
	for _, r := range strings.Split(string(snap.index), "\x00") {
		tab := strings.IndexByte(r, '\t')
		if len(r) < 3 || tab < 0 {
			continue
		}
		if tag, p := r[0], r[tab+1:]; (tag == 'S' || (tag >= 'a' && tag <= 'z')) && !strings.HasPrefix(p, runPrefix) {
			hidden = append(hidden, p)
		}
	}
	sort.Strings(hidden)

	// The work-tree content git does not already name, read from the file system as it is: a regular file is hashed
	// by git (one hash-object for all of them), a symlink is its target text (what git stores; hashing would follow
	// the link), and a path that is not there (deleted, a sparse checkout) or is not a file (an untracked nested
	// repository, "dir/") has no content: its record says what it is. A conflicted file is read whatever its record
	// says: "deleted by them" (u UD) keeps our version in the work tree.
	snap.sums = map[string]string{}
	var paths []string
	consider := func(p string) {
		full := filepath.Join(root, filepath.FromSlash(p))
		fi, err := os.Lstat(full)
		switch {
		case err != nil:
		case fi.Mode()&os.ModeSymlink != 0:
			if target, err := os.Readlink(full); err == nil {
				snap.sums[p] = "symlink " + target
			}
		case fi.Mode().IsRegular():
			paths = append(paths, p)
		}
	}
	for _, rc := range snap.recs {
		submodule := rc.sub != "" && rc.sub[0] == 'S'
		sameAsIndex := rc.y == '.' && rc.kind != 'u' // the index blob id in the record already names the content
		if !submodule && !sameAsIndex {
			consider(rc.path)
		}
	}
	for _, p := range hidden {
		consider(p)
	}
	endHash := trace.Span("fingerprint.hashObjects")
	for i, sum := range hashObjects(root, paths) {
		snap.sums[paths[i]] = sum
	}
	endHash(fmt.Sprint(len(paths), " files"))

	h := sha256.New()
	h.Write([]byte("bmax-state-2\x00"))
	for _, rc := range snap.recs {
		h.Write([]byte(rc.raw))
		h.Write([]byte{0})
		h.Write([]byte(snap.sums[rc.path]))
		h.Write([]byte{'\n'})
	}
	for _, p := range hidden {
		h.Write([]byte("\x00hidden\x00"))
		h.Write([]byte(p))
		h.Write([]byte{0})
		h.Write([]byte(snap.sums[p]))
		h.Write([]byte{'\n'})
	}
	snap.digest = hex.EncodeToString(h.Sum(nil))
	return snap, nil
}

// Fingerprint returns HEAD and a hash of the uncommitted state: every path git status reports (what differs between
// HEAD, the index and the work tree, with the blob ids of HEAD and the index) with the content hash of its work-tree
// file when that differs from the index, every untracked file with its content hash, and every file git was told not
// to look at (skip-worktree, assume-unchanged), whose edits no status shows. Paths under .agents/run/ (the evidence)
// are excluded. Outside a git work tree both fields are empty.
func Fingerprint(root string) result.Tree {
	snap, err := readSnapshot(root)
	if err != nil {
		return result.Tree{}
	}
	return result.Tree{Head: snap.head, DiffHash: snap.digest}
}

// hashObjects returns the git blob id of each path, in order, with one `git hash-object --stdin-paths` for all of
// them (one process, whatever the number of files). git stops at the first path it cannot read: that path gets an
// empty id and the batch goes on from the next one, so an unreadable or vanished file costs one more process, not
// one per file. A path git cannot take on a line gets a process of its own: a newline in the name, or a leading
// double quote (git unquotes such a line as a C string, and would hash another file or stop).
func hashObjects(root string, paths []string) []string {
	sums := make([]string, len(paths))
	var batch []int
	for i, p := range paths {
		if strings.ContainsAny(p, "\n\r") || strings.HasPrefix(p, `"`) {
			sum, _ := git(root, "hash-object", "--", p) // unreadable file: empty hash
			sums[i] = strings.TrimSpace(string(sum))
			continue
		}
		batch = append(batch, i)
	}
	for len(batch) > 0 {
		var in bytes.Buffer
		for _, i := range batch {
			in.WriteString(paths[i])
			in.WriteByte('\n')
		}
		end := trace.Span("git hash-object")
		cmd := exec.Command("git", "hash-object", "--stdin-paths")
		cmd.Dir = root
		cmd.Stdin = &in
		var out bytes.Buffer
		cmd.Stdout = &out
		err := cmd.Run()
		end()
		var lines []string
		if s := strings.TrimRight(out.String(), "\n"); s != "" {
			lines = strings.Split(s, "\n")
		}
		if len(lines) > len(batch) {
			lines = lines[:len(batch)]
		}
		for k, line := range lines {
			sums[batch[k]] = strings.TrimSpace(line)
		}
		if err == nil && len(lines) == len(batch) {
			break
		}
		// batch[len(lines)] is the path git could not read: it keeps an empty id
		batch = batch[min(len(lines)+1, len(batch)):]
	}
	return sums
}

// State is the git state a gate starts from, captured once and handed to every script of the gate.
type State struct {
	Tree  result.Tree // Fingerprint(root)
	Index string      // hex sha256 of `git ls-files -s -v -z`
	Base  string      // the commit the changes are measured against: HEAD for worktree and staged, the branch base for branch; "" when unborn
	// BranchBase is what builtins compare with in every gate (scope.BranchBase: BMAX_GUARD_BASE, else the
	// merge-base with origin/HEAD, else HEAD); "" when unborn.
	BranchBase string
	Changed    []string // the files scope.Changed(root, b) lists, from the same status; scope.Candidates(root) when all
	Deleted    []string // the changed paths absent from the work tree (deleted, renamed away, or outside a sparse checkout): with Changed, what a script that receives no files matches files: against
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
	defer trace.Span("git rev-parse")()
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
	switch b {
	case scope.Worktree, scope.Staged, scope.Branch:
	default:
		return st, fmt.Errorf("unknown change base %q", b)
	}
	snap, err := readSnapshot(root)
	if err != nil {
		return st, err
	}
	st.Tree = result.Tree{Head: snap.head, DiffHash: snap.digest}
	sum := sha256.Sum256(snap.index)
	st.Index = hex.EncodeToString(sum[:])
	if st.BranchBase, err = scope.BranchBaseAt(root, snap.head); err != nil {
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
		st.Changed, st.Deleted, err = changed(root, b, st.Base, snap)
	}
	if err != nil {
		return st, err
	}
	st.Status = snap.status
	st.IndexFile, st.AltIndex = IndexFile(root)
	return st, nil
}

// changed is scope.ChangedAndDeleted computed from a snapshot instead of from more passes over the work tree:
//   - staged: the paths whose index entry differs from HEAD (deletions are listed apart);
//   - worktree: every path the status reports, staged, unstaged or untracked (deleted files are listed apart);
//   - branch: the same, plus what changed between the base and HEAD, read from the two commits (no work-tree file is
//     read). A file changed after the base and restored to its base content in the work tree is listed: a script
//     sees one file more than a direct diff with the base would give, never one less.
//
// The second result holds the deleted paths: from the records (a deletion, the original path of a rename) and, on a
// branch, from the same diff that lists the other changes.
func changed(root string, b scope.Base, base string, snap snapshot) (files, deleted []string, err error) {
	if b == scope.Branch && base != "" && snap.head == "" {
		// a branch base before the first commit of this branch (BMAX_GUARD_BASE on an orphan branch): the records
		// say what differs from nothing, not from the base; rare enough to ask git the long way
		return scope.ChangedAndDeleted(root, b)
	}
	var gone []string
	for _, rc := range snap.recs {
		if rc.kind == '2' && rc.orig != "" && (b != scope.Staged || rc.x == 'R') {
			// the original path of a rename; on the staged base only of one the index holds (a rename in the work
			// tree alone, git add -N, leaves the original in the commit)
			gone = append(gone, rc.orig)
		}
		if b == scope.Staged {
			stagedDeletion := rc.x == 'D' && rc.kind != 'u'
			if stagedDeletion {
				gone = append(gone, rc.path)
			}
			if rc.kind == '?' || rc.x == '.' || stagedDeletion {
				continue
			}
		} else if rc.sub == "S..U" || sameAsHead(rc, snap.sums[rc.path]) {
			// a submodule whose only change is untracked files in it, and a change staged then undone in the work
			// tree: git diff against HEAD lists neither
			continue
		}
		files = append(files, rc.path)
	}
	if b == scope.Branch && base != "" && base != snap.head {
		out, err := git(root, "diff", "--name-status", "-z", "--no-renames", base, snap.head)
		if err != nil {
			return nil, nil, fmt.Errorf("git diff %s %s: %w", base, snap.head, err)
		}
		kept, dels := scope.SplitNameStatus(out)
		files, gone = append(files, kept...), append(gone, dels...)
	}
	files, missing := scope.Partition(root, files)
	return files, scope.Gone(root, append(missing, gone...)), nil
}

// sameAsHead reports whether the work-tree file of an ordinary change record holds what HEAD holds (same blob, same
// mode) although the index differs: a change staged and then undone in the work tree.
func sameAsHead(rc statusRec, work string) bool {
	return rc.kind == '1' && rc.x != '.' && rc.y != '.' && work != "" && work == rc.blobHead && rc.modeWork == rc.modeHead
}

// Status is the status a capture records (statusArgs, without the branch header): a compact, path-keyed view of
// what differs from HEAD, cheap enough to take after every script.
func Status(root string) (string, error) {
	out, err := git(root, statusArgs(false)...)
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
