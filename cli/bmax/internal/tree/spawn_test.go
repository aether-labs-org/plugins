package tree_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aether-labs-org/plugins/cli/bmax/internal/tree"
)

// countGit puts a git shim first on PATH that logs every invocation, and returns a func that reads the count.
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

// The cost of a fingerprint must not grow with the number of untracked files: one git process per file is what
// made a gate over 1000 untracked files spawn 6000 git processes.
func TestFingerprintSpawnsIndependentOfUntracked(t *testing.T) {
	d := repo(t)
	for i := 0; i < 40; i++ {
		write(t, d, fmt.Sprintf("gen/f%02d.txt", i), fmt.Sprintf("content %d\n", i))
	}
	calls := countGit(t)
	tree.Fingerprint(d)
	if n := calls(); n > 5 {
		t.Fatalf("Fingerprint spawned %d git processes for 40 untracked files; want a constant <= 5", n)
	}
}

// The batched hashing must give the same DiffHash as hashing each file on its own process. (Until 0.6 the
// reference was `git diff HEAD --binary` plus the untracked files, to keep stop-state.json's green fingerprint valid
// across that upgrade; 0.6 dropped the green fingerprint, and the state is now one git status: the reference follows.)
func TestFingerprintSameHashAsPerFile(t *testing.T) {
	d := repo(t)
	write(t, d, "a.txt", "changed\n")
	write(t, d, "dir with space/ü.txt", "u\n")
	write(t, d, "z.bin", "\x00\x01\x02")
	got := tree.Fingerprint(d)

	run := func(args ...string) []byte {
		cmd := exec.Command("git", append([]string{"-c", "core.quotepath=off"}, args...)...)
		cmd.Dir = d
		out, _ := cmd.Output()
		return out
	}
	h := sha256.New()
	h.Write([]byte("bmax-state-2\x00"))
	status := run("status", "--porcelain=v2", "-z", "--untracked-files=all", "--", ".", ":(exclude).agents/run")
	for _, rec := range strings.Split(string(status), "\x00") {
		if len(rec) < 3 {
			continue
		}
		var path string
		var hash bool
		if rec[0] == '?' {
			path, hash = rec[2:], true
		} else {
			f := strings.SplitN(rec, " ", 9) // 1 XY sub mH mI mW hH hI path
			path, hash = f[8], f[1][1] != '.'
		}
		h.Write([]byte(rec))
		h.Write([]byte{0})
		if hash {
			h.Write([]byte(strings.TrimSpace(string(run("hash-object", "--", path)))))
		}
		h.Write([]byte{'\n'})
	}
	if want := hex.EncodeToString(h.Sum(nil)); got.DiffHash != want {
		t.Fatalf("DiffHash %s, per-file reference %s", got.DiffHash, want)
	}
}
