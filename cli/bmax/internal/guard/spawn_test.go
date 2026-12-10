package guard

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func countGit(t *testing.T) func() int {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	shim := fmt.Sprintf("#!/bin/sh\necho x >> %q\nexec %q \"$@\"\n", log, real)
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() int {
		b, _ := os.ReadFile(log)
		os.Remove(log)
		return strings.Count(string(b), "x\n")
	}
}

// Reading the base must not cost one git process per file: with one per accepted ADR, guidance file, baseline and
// config file, a repository with 200 ADRs paid 227 git processes per guard run (each gate runs guard).
func TestCheckSpawnsIndependentOfADRCount(t *testing.T) {
	d, _ := harness(t)
	for i := 10; i < 50; i++ {
		write(t, d, fmt.Sprintf("docs/adr/%04d-x.md", i), "---\nstatus: accepted\n---\n# x\n")
	}
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "more adrs")
	base := git(t, d, "rev-parse", "HEAD")
	calls := countGit(t)
	if v, _ := check(t, d, base); len(v) != 0 {
		t.Fatalf("unexpected: %s", whats(v))
	}
	if n := calls(); n > 15 {
		t.Fatalf("Check spawned %d git processes with 43 ADRs at the base; want a constant <= 15", n)
	}
}

// An edited accepted ADR is still found when the base is read in one batch.
func TestCheckBatchStillSeesEditedADR(t *testing.T) {
	d, base := harness(t)
	sub(t, d, "docs/adr/0001-lint.md", "We lint.", "We lint less.")
	v, _ := check(t, d, base)
	if !strings.Contains(whats(v), "docs/adr/0001-lint.md: accepted ADR edited") {
		t.Fatalf("got %q", whats(v))
	}
}

// A guide whose path holds spaces, deleted since the base, is still reported through the batch.
func TestCheckBatchPathWithSpaces(t *testing.T) {
	d, _ := harness(t)
	write(t, d, "docs/my guide.md", "# g\n")
	sub(t, d, ".agents/bmax.yml", "guides: [AGENTS.md, docs/review.md]", "guides: [AGENTS.md, docs/review.md, docs/my guide.md]")
	git(t, d, "add", "-A")
	git(t, d, "commit", "-q", "-m", "guide with space")
	base := git(t, d, "rev-parse", "HEAD")
	os.Remove(filepath.Join(d, "docs/my guide.md"))
	v, _ := check(t, d, base)
	if !strings.Contains(whats(v), "docs/my guide.md: guide deleted") {
		t.Fatalf("got %q", whats(v))
	}
}
