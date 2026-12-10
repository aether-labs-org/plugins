package reduce

import (
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mayMatch is a pre-filter: it must accept every line the vocabulary matches (case folding included).
func TestMayMatchNeverDropsAMatch(t *testing.T) {
	frags := []string{"error", "ERRORS", "Fail", "FAILED", "failure", "Exception", "PANIC", "Traceback", "TRACEBACK",
		"ERRORſ", "fatal", "FaTaL", "err", "fai", "exceptional", "panicky", " ", "_", ":", "-", "é", "x", "0"}
	rng := rand.New(rand.NewSource(2))
	for i := 0; i < 50000; i++ {
		var b strings.Builder
		for j := rng.Intn(6); j >= 0; j-- {
			b.WriteString(frags[rng.Intn(len(frags))])
		}
		l := b.String()
		if Vocabulary.MatchString(l) && !mayMatch(l) {
			t.Fatalf("mayMatch(%q) = false but the vocabulary matches", l)
		}
	}
}

func BenchmarkFromFile(b *testing.B) {
	var in strings.Builder
	for i := 0; i < 100000; i++ {
		in.WriteString("[INFO] 2026-12-08 12:00:00 o.s.b.t.c.SpringBootTestContextBootstrapper Test PASSED in com.example.OrderServiceTest (took 12 ms)\n")
	}
	p := filepath.Join(b.TempDir(), "output.log")
	os.WriteFile(p, []byte(in.String()), 0o600)
	b.SetBytes(int64(in.Len()))
	for i := 0; i < b.N; i++ {
		FromFile(p)
	}
}
