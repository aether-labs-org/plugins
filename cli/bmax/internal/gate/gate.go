// Package gate runs a gate: the scripts of bmax.yml in order, under a lock, and
// the verdict over them.
package gate

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/aether-labs-org/plugins/cli/bmax/internal/config"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/evidence"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/reduce"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/result"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/reuse"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/script"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/trace"
	"github.com/aether-labs-org/plugins/cli/bmax/internal/tree"
)

// maxTreeChanged is how many changed paths a gate names; the rest is counted.
const maxTreeChanged = 10

// LockWait is how long a gate waits for another gate to finish.
var LockWait = 30 * time.Second

// Result is the outcome of one gate run.
type Result struct {
	ID, Name   string
	Scripts    []result.Result
	Reductions []reduce.Reduction // parallel to Scripts; filled for scripts that did not pass
	// Status is Pass unless a script failed or errored, or a security script skipped.
	Status         result.Status
	Spent, Ceiling time.Duration
	OverCeiling    bool
	StartedAt      time.Time

	// TreeChanged holds up to ten (sorted) paths a script of the gate created or changed in the work tree, and
	// TreeChangedMore the number of paths beyond those. A gate that changes the tree stores no reusable result.
	TreeChanged     []string
	TreeChangedMore int
}

// Counts returns N scripts, P passed, F failed (failed, errored, or a skipped
// security script) and S skipped (the others).
func (r Result) Counts() (n, p, f, s int) {
	n = len(r.Scripts)
	for _, sr := range r.Scripts {
		switch {
		case sr.Status == result.Pass:
			p++
		case sr.Status == result.Skip && sr.Class != "security":
			s++
		default:
			f++
		}
	}
	return
}

// Verdict derives the status from the script results.
func Verdict(scripts []result.Result) result.Status {
	for _, sr := range scripts {
		switch {
		case sr.Status == result.Fail, sr.Status == result.Error:
			return result.Fail
		case sr.Status == result.Skip && sr.Class == "security":
			return result.Fail
		}
	}
	return result.Pass
}

// ExitCode is 0 for a passed gate and 1 for a failed one.
func (r Result) ExitCode() int {
	if r.Status == result.Pass {
		return 0
	}
	return 1
}

// Run runs gate name. The returned error is infrastructure (unknown gate, lock
// timeout, evidence); script failures are in the Result.
func Run(ctx context.Context, e script.Exec, name string) (Result, error) {
	g, ok := e.Cfg.Gates[name]
	if !ok {
		return Result{}, fmt.Errorf("unknown gate %q", name)
	}
	release, err := lock(e.Root)
	if err != nil {
		return Result{}, err
	}
	defer release()
	return run(ctx, e, name, g, nil)
}

// RunUnlessReusable is the Stop hook's step: under one hold of the gate lock it reads the git state, and runs gate
// name on that state unless every script of it would be reused (Reusable); then skipped is true and nothing ran.
// Holding the lock from the read to the end of the run keeps another gate from changing the tree in between, and
// the work tree is read once.
func RunUnlessReusable(ctx context.Context, e script.Exec, name string) (skipped bool, r Result, err error) {
	g, ok := e.Cfg.Gates[name]
	if !ok {
		return false, Result{}, fmt.Errorf("unknown gate %q", name)
	}
	release, err := lock(e.Root)
	if err != nil {
		return false, Result{}, err
	}
	defer release()
	var state *tree.State
	if reuseAllowed(e) {
		e.Gate, e.Changes = name, scopeBase(g.Changes)
		if st, err := tree.Capture(e.Root, e.Changes, e.All); err == nil {
			if reusableOn(e, g, &st) {
				return true, Result{}, nil
			}
			state = &st
		}
	}
	r, err = run(ctx, e, name, g, state)
	return false, r, err
}

func lock(root string) (release func(), err error) {
	defer trace.Span("gate.lock")()
	return Acquire(root, LockWait)
}

// run runs gate g under the lock the caller holds, from state when the caller read it under that lock, else from a
// state it reads itself.
func run(ctx context.Context, e script.Exec, name string, g config.Gate, state *tree.State) (Result, error) {
	started := time.Now()
	ev, err := evidence.Create(e.Root, started)
	if err != nil {
		return Result{}, fmt.Errorf("cannot create evidence: %w", err)
	}
	e.Gate = name
	e.Changes = scopeBase(g.Changes)
	out := Result{ID: ev.ID, Name: name, Ceiling: g.Ceiling, StartedAt: started}
	// A script that failed (or passed only after a retry) on a state a PASS was stored for contradicts that PASS:
	// forget it, whatever else this run stores, also under --fresh and also when the gate was interrupted.
	defer func() {
		if err := reuse.Forget(e.Root, out.Scripts); err != nil {
			fmt.Fprintf(os.Stderr, "bmax: warning: forgetting a stored result: %v\n", err)
		}
	}()

	// The git state is read once and handed to every script; outside a git work tree the scripts read it
	// themselves, as a lone `bmax run` does.
	if state == nil {
		if st, err := tree.Capture(e.Root, e.Changes, e.All); err == nil {
			state = &st
		}
	}
	e.State = state
	var start result.Tree
	if state != nil {
		start = state.Tree
	}
	if os.Getenv("BMAX_FRESH") == "1" {
		e.Fresh = true
	}
	changed := map[string]bool{}
	for _, sid := range g.Scripts {
		sr, err := e.Script(ctx, sid, nil)
		if err != nil {
			return out, fmt.Errorf("script %s: %w", sid, err)
		}
		out.Scripts = append(out.Scripts, sr)
		if state != nil && ranProcess(e, sid, sr) {
			if after, serr := tree.Status(e.Root); serr == nil && after != state.Status {
				for _, p := range tree.StatusDiff(state.Status, after) {
					changed[p] = true
				}
				// the scripts that follow see the tree as it is now
				if st, cerr := tree.Capture(e.Root, e.Changes, e.All); cerr == nil {
					state = &st
				} else {
					state = nil
				}
				e.State = state
			}
		}
		var red reduce.Reduction
		if sr.Status != result.Pass && sr.Evidence.Log != "" {
			red, _ = reduce.FromFile(filepath.Join(e.Root, sr.Evidence.Log))
		}
		out.Reductions = append(out.Reductions, red)
		if ctx.Err() != nil {
			break
		}
	}
	out.TreeChanged, out.TreeChangedMore = capPaths(changed)
	out.Spent = time.Since(started)
	out.Status = Verdict(out.Scripts)
	out.OverCeiling = g.Ceiling > 0 && out.Spent > g.Ceiling
	if err := writeMeta(ev, out); err != nil {
		return out, err
	}
	if storable(ctx, e, out, start) {
		endStore := trace.Span("gate.store")
		if err := reuse.Store(e.Root, name, out.Scripts); err != nil {
			fmt.Fprintf(os.Stderr, "bmax: warning: storing reusable results: %v\n", err)
		}
		endStore()
	}
	endPrune := trace.Span("gate.prune")
	if err := evidence.Prune(e.Root, ev.ID, evidence.MaxRuns, evidence.MaxBytes, reuse.Pinned(e.Root)); err != nil {
		fmt.Fprintf(os.Stderr, "bmax: warning: pruning old runs: %v\n", err)
	}
	endPrune()
	return out, nil
}

// storable reports whether the PASSes of a gate run may be stored for reuse. They describe the state the gate
// started from, so nothing is stored when a script changed the tree, when the tree differs at the end from the
// captured one, when the gate was interrupted or a script errored, or when the gate had no captured state.
func storable(ctx context.Context, e script.Exec, out Result, start result.Tree) bool {
	if e.State == nil || e.State.AltIndex || len(out.TreeChanged) > 0 || out.TreeChangedMore > 0 || ctx.Err() != nil || !reuse.Enabled(e.Root) {
		return false
	}
	for _, sr := range out.Scripts {
		if sr.Status == result.Error {
			return false
		}
	}
	return tree.Fingerprint(e.Root) == start
}

// Reusable reports whether running gate name now would execute nothing: every script would skip without failing
// the gate or has a stored PASS for the current state. It runs no script and creates no evidence. Always false
// under BMAX_FRESH=1, with Fresh set, with submodules, or outside a git work tree.
func Reusable(e script.Exec, name string) bool {
	g, ok := e.Cfg.Gates[name]
	if !ok || !reuseAllowed(e) {
		return false
	}
	e.Gate, e.Changes = name, scopeBase(g.Changes)
	st, err := tree.Capture(e.Root, e.Changes, e.All)
	return err == nil && reusableOn(e, g, &st)
}

func reuseAllowed(e script.Exec) bool {
	return !e.Fresh && os.Getenv("BMAX_FRESH") != "1" && reuse.Enabled(e.Root)
}

// reusableOn reports whether every script of g has a stored PASS for state st or would skip without failing the gate.
func reusableOn(e script.Exec, g config.Gate, st *tree.State) bool {
	e.State = st
	if st.AltIndex {
		return false // the hook reads another index than the one a stored PASS saw
	}
	for _, sid := range g.Scripts {
		if !e.CanReuse(sid) {
			return false
		}
	}
	return len(g.Scripts) > 0
}

// ranProcess reports whether a script of the gate started an external process (a builtin or a skipped script
// cannot have written to the tree).
func ranProcess(e script.Exec, id string, sr result.Result) bool {
	return e.Cfg.Scripts[id].Builtin == "" && sr.Status != result.Skip && sr.ReusedFrom == ""
}

// capPaths returns the sorted paths, at most maxTreeChanged of them, and how many were left out.
func capPaths(set map[string]bool) ([]string, int) {
	if len(set) == 0 {
		return nil, 0
	}
	paths := make([]string, 0, len(set))
	for p := range set {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	if len(paths) > maxTreeChanged {
		return paths[:maxTreeChanged], len(paths) - maxTreeChanged
	}
	return paths, 0
}

// Meta is gate.json, stored in the gate's evidence directory.
type Meta struct {
	ID          string    `json:"id"`
	Gate        string    `json:"gate"`
	Status      string    `json:"status"`
	Scripts     []string  `json:"scripts"` // run ids, in order
	SpentMS     int64     `json:"spent_ms"`
	CeilingMS   int64     `json:"ceiling_ms"`
	OverCeiling bool      `json:"over_ceiling"`
	StartedAt   time.Time `json:"started_at"`
}

func writeMeta(ev evidence.Run, r Result) error {
	m := Meta{ID: r.ID, Gate: r.Name, Status: string(r.Status), Scripts: []string{}, SpentMS: r.Spent.Milliseconds(),
		CeilingMS: r.Ceiling.Milliseconds(), OverCeiling: r.OverCeiling, StartedAt: r.StartedAt.UTC()}
	for _, sr := range r.Scripts {
		m.Scripts = append(m.Scripts, sr.ID)
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(ev.Dir, "gate.json"), append(b, '\n'), 0o600)
}

// LoadMeta reads gate.json of a gate run; ok=false when id is not a gate run.
func LoadMeta(root, id string) (Meta, bool) {
	var m Meta
	b, err := os.ReadFile(filepath.Join(root, ".agents", "run", "runs", id, "gate.json"))
	if err != nil {
		return m, false
	}
	return m, json.Unmarshal(b, &m) == nil
}

// MarshalJSON is the --json output of a gate (the gate definition of bmax schema result).
func (r Result) MarshalJSON() ([]byte, error) {
	scripts := r.Scripts
	if scripts == nil {
		scripts = []result.Result{}
	}
	return json.Marshal(struct {
		ID          string          `json:"id"`
		Gate        string          `json:"gate"`
		Status      result.Status   `json:"status"`
		SpentMS     int64           `json:"spent_ms"`
		CeilingMS   int64           `json:"ceiling_ms"`
		OverCeiling bool            `json:"over_ceiling"`
		Scripts     []result.Result `json:"scripts"`
	}{r.ID, r.Name, r.Status, r.Spent.Milliseconds(), r.Ceiling.Milliseconds(), r.OverCeiling, scripts})
}
