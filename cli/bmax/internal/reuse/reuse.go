// Package reuse lets a gate skip a script that already passed on the exact same state. A PASS is keyed by the git
// state (HEAD, index, work tree, base), the script's configuration and the tools it requires; the key is stored in
// .agents/run/reuse.json and in the meta.json of the run that produced it. A hit needs both, and the entry must be
// younger than Window: reuse is a cache of a verdict, never a substitute for a fresh run when the state differs.
package reuse

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"github.com/aether-labs-org/plugins/cli/bmax/internal/config"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/evidence"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/result"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/scope"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/tree"
)

// Window is how long a stored PASS may be reused. It caps the age of a verdict against slow drift outside git
// (tests that depend on the date, a republished SNAPSHOT, a tool that is not in requires). Fixed, not configurable.
const Window = 24 * time.Hour

// skew is how far in the future an entry's end time may be before it is distrusted (a clock that moved back).
const skew = time.Minute

// Now is the clock; tests replace it.
var Now = time.Now

// Path is the store, relative to the repository root.
const Path = ".agents/run/reuse.json"

// tool is the identity of a required binary as PATH resolves it.
type tool struct {
	Name  string
	Path  string
	Size  int64
	MTime int64
}

// keyDoc is the canonical form hashed into a key: struct field order, sorted map keys.
type keyDoc struct {
	Version string
	OS      string
	Arch    string
	Tree    result.Tree
	Index   string
	Base    string
	Changes scope.Base
	All     bool
	ID      string
	Script  config.Script
	Files   []string
	Tools   []tool
	Date    string `json:",omitempty"`
	// BranchBase: a builtin compares with it whatever the gate's changes are (the guard's base).
	BranchBase string `json:",omitempty"`
}

// Key identifies the state and the script a result belongs to. Two executions with the same key would run the
// same command over the same git state with the same tools; staging a file, committing, editing the work tree,
// changing the script's configuration or upgrading a required binary changes it. Scripts with exceptions also
// depend on the date, because exceptions expire, and builtins on the branch base they compare with.
func Key(st tree.State, changes scope.Base, all bool, bmaxVersion, id string, s config.Script, files []string) string {
	doc := keyDoc{
		Version: bmaxVersion, OS: runtime.GOOS, Arch: runtime.GOARCH,
		Tree: st.Tree, Index: st.Index, Base: st.Base, Changes: changes, All: all,
		ID: id, Script: s,
	}
	doc.Files = append([]string(nil), files...)
	sort.Strings(doc.Files)
	for _, name := range s.Requires {
		doc.Tools = append(doc.Tools, stamp(name))
	}
	if len(s.Exceptions) > 0 {
		doc.Date = Now().Format("2006-01-02")
	}
	if s.Builtin != "" {
		doc.BranchBase = st.BranchBase
	}
	b, _ := json.Marshal(doc) // strings, numbers and maps with string keys: cannot fail
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func stamp(name string) tool {
	t := tool{Name: name, Path: "missing"}
	p, err := exec.LookPath(name)
	if err != nil {
		return t
	}
	t.Path = p
	if fi, err := os.Stat(p); err == nil {
		t.Size, t.MTime = fi.Size(), fi.ModTime().UnixNano()
	}
	return t
}

// Enabled is false in a repository with submodules: a change inside one is invisible to the state.
func Enabled(root string) bool {
	_, err := os.Stat(filepath.Join(root, ".gitmodules"))
	return err != nil
}

type entry struct {
	Script string    `json:"script"`
	Gate   string    `json:"gate"`
	Run    string    `json:"run"`
	End    time.Time `json:"end"`
}

type store struct {
	Version int              `json:"version"`
	Entries map[string]entry `json:"entries"`
}

func storePath(root string) string { return filepath.Join(root, filepath.FromSlash(Path)) }

// read returns the store; a missing, torn or unrecognised file is an empty store (a miss), never an error: the
// Stop hook reads it while another bmax may be writing.
func read(root string) store {
	empty := store{Version: 1, Entries: map[string]entry{}}
	b, err := os.ReadFile(storePath(root))
	if err != nil {
		return empty
	}
	var s store
	if json.Unmarshal(b, &s) != nil || s.Version != 1 || s.Entries == nil {
		return empty
	}
	return s
}

// live reports whether an entry is inside the window (and not from the future).
func (e entry) live(now time.Time) bool {
	return now.Sub(e.End) <= Window && e.End.Sub(now) <= skew
}

// Lookup returns the stored PASS for key, if one is still valid: an entry for id younger than Window whose run
// still exists, with status pass, a single attempt, the same script id and the same key in its meta.json. The
// returned result is that meta with ReusedFrom set to the run id.
func Lookup(root, key, id string) (result.Result, bool) {
	e, ok := read(root).Entries[key]
	if !ok || e.Script != id || !e.live(Now()) {
		return result.Result{}, false
	}
	meta, err := evidence.Load(root, e.Run)
	if err != nil || meta.Status != result.Pass || meta.Attempts != 1 || meta.Script != id || meta.ReuseKey != key {
		return result.Result{}, false
	}
	meta.ReusedFrom = e.Run
	return meta, true
}

// Store records the results that may be reused under gate: those with a ReuseKey, status pass, one attempt (a
// PASS after a retry was flaky) and not themselves reused. It drops expired entries and entries whose run
// directory is gone, and writes the file atomically. The caller holds the gate lock when there is one.
func Store(root, gate string, results []result.Result) error {
	now := Now()
	s := read(root)
	for k, e := range s.Entries {
		if !e.live(now) || !runExists(root, e.Run) {
			delete(s.Entries, k)
		}
	}
	for _, r := range results {
		if r.ReuseKey == "" || r.ReusedFrom != "" || r.Status != result.Pass || r.Attempts != 1 {
			continue
		}
		end := r.FinishedAt
		if end.IsZero() {
			end = now
		}
		s.Entries[r.ReuseKey] = entry{Script: r.Script, Gate: gate, Run: r.ID, End: end.UTC()}
	}
	return write(root, s)
}

// Forget deletes the stored entry of every result that has a ReuseKey and did not pass cleanly: a status other than
// pass, or a pass that needed a retry. The entry is for the same key, that is the same state and script, so what it
// stands for was just contradicted (a failure the key cannot see: a file outside the repository, the clock, the
// network; or a flaky test). Without it the next gate would serve the old PASS. A gate calls it after every run,
// whatever it stored, and `bmax run <script>` calls it for its result. The caller holds the gate lock when it can.
func Forget(root string, results []result.Result) error {
	var keys []string
	for _, r := range results {
		if r.ReuseKey != "" && r.ReusedFrom == "" && (r.Status != result.Pass || r.Attempts > 1) {
			keys = append(keys, r.ReuseKey)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	s := read(root)
	dropped := false
	for _, k := range keys {
		if _, ok := s.Entries[k]; ok {
			delete(s.Entries, k)
			dropped = true
		}
	}
	if !dropped {
		return nil
	}
	return write(root, s)
}

// write stores s atomically: a temporary file in the same directory, then a rename.
func write(root string, s store) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(storePath(root))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".reuse-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, storePath(root)); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

func runExists(root, id string) bool {
	_, err := evidence.Load(root, id)
	return err == nil
}

// Pinned lists the runs evidence pruning must keep: for each (script, gate), the run of the newest entry still
// inside the window. Without it a gate of five scripts creates six runs and the evidence of a slow gate would be
// pruned before the push that reuses it.
func Pinned(root string) map[string]bool {
	now := Now()
	type pair struct{ script, gate string }
	newest := map[pair]entry{}
	for _, e := range read(root).Entries {
		if !e.live(now) {
			continue
		}
		p := pair{e.Script, e.Gate}
		if cur, ok := newest[p]; !ok || e.End.After(cur.End) {
			newest[p] = e
		}
	}
	out := map[string]bool{}
	for _, e := range newest {
		out[e.Run] = true
	}
	return out
}
