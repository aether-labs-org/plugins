package guard

import "testing"

// A script that opted out of result reuse (its inputs live outside git) must not be opted back in without an
// ADR: a reused PASS is a gate that passes without executing.
func TestGuardReuseEnabledIsLoosening(t *testing.T) {
	d, _ := harness(t)
	sub(t, d, ".agents/bmax.yml", "tc: { run: tsc }", "tc: { run: tsc, reuse: false }")
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "tc opts out of reuse")
	base := git(t, d, "rev-parse", "HEAD")

	if v, _ := check(t, d, base); len(v) != 0 {
		t.Fatalf("nothing changed: %s", whats(v))
	}
	sub(t, d, ".agents/bmax.yml", "tc: { run: tsc, reuse: false }", "tc: { run: tsc }")
	v, _ := check(t, d, base)
	if len(v) != 1 || v[0].What != "reuse enabled" || v[0].Target != ".agents/bmax.yml#tc" {
		t.Fatalf("removing reuse: false: %s", whats(v))
	}
	// reuse: true is the same loosening as dropping the key
	sub(t, d, ".agents/bmax.yml", "tc: { run: tsc }", "tc: { run: tsc, reuse: true }")
	if v, _ := check(t, d, base); len(v) != 1 || v[0].What != "reuse enabled" {
		t.Fatalf("reuse: true: %s", whats(v))
	}
}

func TestGuardReuseEnabledReleasedByADR(t *testing.T) {
	d, _ := harness(t)
	sub(t, d, ".agents/bmax.yml", "tc: { run: tsc }", "tc: { run: tsc, reuse: false }")
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "tc opts out of reuse")
	base := git(t, d, "rev-parse", "HEAD")
	sub(t, d, ".agents/bmax.yml", "tc: { run: tsc, reuse: false }", "tc: { run: tsc }")
	write(t, d, "docs/adr/0009-reuse.md", "# 9\n\nStatus: accepted\n\nThe type check is deterministic: `.agents/bmax.yml#tc` may be reused.\n")
	v, rel := check(t, d, base)
	if len(v) != 0 || len(rel) != 1 {
		t.Fatalf("an ADR naming the script must release it: violations %s, released %d", whats(v), len(rel))
	}
}

func TestGuardReuseDisabledIsNotALoosening(t *testing.T) {
	d, base := harness(t)
	sub(t, d, ".agents/bmax.yml", "tc: { run: tsc }", "tc: { run: tsc, reuse: false }")
	if v, _ := check(t, d, base); len(v) != 0 {
		t.Fatalf("opting out of reuse is stricter: %s", whats(v))
	}
}
