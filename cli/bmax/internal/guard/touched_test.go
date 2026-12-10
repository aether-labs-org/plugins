package guard

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// blobReads records every base blob the guard reads while fn runs.
func blobReads(t *testing.T, fn func()) []string {
	t.Helper()
	var specs []string
	onBlobRead = func(spec string) { specs = append(specs, spec) }
	defer func() { onBlobRead = nil }()
	fn()
	return specs
}

func countPrefix(specs []string, base, prefix string) int {
	n := 0
	for _, s := range specs {
		if strings.HasPrefix(s, base+":"+prefix) {
			n++
		}
	}
	return n
}

func addADRs(t *testing.T, d string, n int) string {
	t.Helper()
	for i := 10; i < 10+n; i++ {
		write(t, d, fmt.Sprintf("docs/adr/%04d-x.md", i), "---\nstatus: accepted\n---\n# x\n")
	}
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "more adrs")
	return git(t, d, "rev-parse", "HEAD")
}

// An accepted ADR outside the diff is identical to the base: reading it cannot change the verdict.
func TestGuardReadsNoUnchangedADR(t *testing.T) {
	d, _ := harness(t)
	base := addADRs(t, d, 200)
	var violations []Loosening
	specs := blobReads(t, func() { violations, _ = check(t, d, base) })
	if len(violations) != 0 {
		t.Fatalf("unexpected: %s", whats(violations))
	}
	if n := countPrefix(specs, base, "docs/adr/"); n != 0 {
		t.Fatalf("the guard read %d ADR blobs with 200 accepted ADRs and none edited; want 0", n)
	}
}

func TestGuardReadsOnlyTheEditedADR(t *testing.T) {
	d, _ := harness(t)
	base := addADRs(t, d, 50)
	sub(t, d, "docs/adr/0020-x.md", "# x", "# edited")
	var v []Loosening
	specs := blobReads(t, func() { v, _ = check(t, d, base) })
	if len(v) != 1 || v[0].Target != "docs/adr/0020-x.md" || v[0].What != "accepted ADR edited" {
		t.Fatalf("violations: %s", whats(v))
	}
	if n := countPrefix(specs, base, "docs/adr/"); n != 1 {
		t.Fatalf("read %d ADR blobs, want 1: %v", n, specs)
	}
}

func TestGuardDeletedADRStillFound(t *testing.T) {
	d, _ := harness(t)
	base := addADRs(t, d, 5)
	os.Remove(filepath.Join(d, "docs/adr/0012-x.md"))
	v, _ := check(t, d, base)
	if len(v) != 1 || v[0].What != "accepted ADR deleted" || v[0].Target != "docs/adr/0012-x.md" {
		t.Fatalf("violations: %s", whats(v))
	}
}

// git diff does not see an edit behind skip-worktree or assume-unchanged; reading the file does.
func TestGuardEditBehindSkipWorktree(t *testing.T) {
	for _, flag := range []string{"--skip-worktree", "--assume-unchanged"} {
		t.Run(flag, func(t *testing.T) {
			d, base := harness(t)
			git(t, d, "update-index", flag, "docs/adr/0001-lint.md")
			sub(t, d, "docs/adr/0001-lint.md", "We lint.", "We do not lint.")
			if out := git(t, d, "diff", "--name-only", base); strings.Contains(out, "0001-lint.md") {
				t.Skipf("git diff reports the file despite %s", flag)
			}
			v, _ := check(t, d, base)
			if len(v) != 1 || v[0].What != "accepted ADR edited" || v[0].Target != "docs/adr/0001-lint.md" {
				t.Fatalf("an edit behind %s was missed: %s", flag, whats(v))
			}
		})
	}
}

func TestGuardRenamedADR(t *testing.T) {
	d, base := harness(t)
	git(t, d, "mv", "docs/adr/0001-lint.md", "docs/adr/0001-renamed.md")
	v, _ := check(t, d, base)
	if len(v) != 1 || v[0].What != "accepted ADR deleted" || v[0].Target != "docs/adr/0001-lint.md" {
		t.Fatalf("a renamed accepted ADR must be reported as deleted: %s", whats(v))
	}
}

func TestGuardStrictnessOnlyTouched(t *testing.T) {
	d, base := harness(t)
	write(t, d, "src/other.ts", "export {}\n")
	specs := blobReads(t, func() {
		if v, _ := check(t, d, base); len(v) != 0 {
			t.Fatalf("unexpected: %s", whats(v))
		}
	})
	if n := countPrefix(specs, base, "tsconfig.json"); n != 0 {
		t.Fatalf("an untouched strictness file was read %d times", n)
	}
	sub(t, d, "tsconfig.json", `"strict": true`, `"strict": false`)
	v, _ := check(t, d, base)
	if len(v) != 1 || !strings.Contains(v[0].What, "type-strictness: strict true -> false") {
		t.Fatalf("a touched tsconfig.json loosening was missed: %s", whats(v))
	}
}

// The number of git processes does not depend on how many ADRs there are, and the whole base tree is no longer listed.
func TestGuardSpawnsIndependentOfADRCountAfterDiffOnly(t *testing.T) {
	d, _ := harness(t)
	base := addADRs(t, d, 150)
	calls := countGit(t)
	check(t, d, base)
	if n := calls(); n > 14 {
		t.Fatalf("Check spawned %d git processes with 153 ADRs; want a constant <= 14", n)
	}
}
