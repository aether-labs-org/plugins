package format

import (
	"bufio"
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/aether-labs-org/plugins/cli/bmax/internal/result"
)

func init() { register("errorformat", errorformat) }

// errorformat applies one regular expression with named groups
// (file, line, col, rule, severity, message) to each line of the output.
func errorformat(in Input) ([]result.Finding, bool, error) {
	re, err := regexp.Compile(in.Pattern)
	if err != nil {
		return nil, false, fmt.Errorf("invalid errorformat pattern: %v", err)
	}
	names := re.SubexpNames()
	var out []result.Finding
	last := -1 // index of the finding that continuation lines extend
	sc := bufio.NewScanner(bytes.NewReader(in.Output))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		raw := strings.TrimRight(sc.Text(), "\r")
		m := re.FindStringSubmatch(raw)
		if m == nil {
			// An indented line right after a finding continues its message
			// (pyright, javac); a caret line only points at the column.
			t := strings.TrimSpace(raw)
			if last >= 0 && t == "^" {
				continue
			}
			if last >= 0 && t != "" && (raw[0] == ' ' || raw[0] == '\t') && len(out[last].Message) < maxMessage {
				out[last].Message = clip(strings.TrimSpace(out[last].Message + " " + t))
			} else {
				last = -1
			}
			continue
		}
		f := result.Finding{Severity: "error"}
		for i, n := range names {
			if n == "" || i >= len(m) {
				continue
			}
			switch n {
			case "file":
				f.File = m[i]
			case "line":
				f.Line, _ = strconv.Atoi(m[i])
			case "col":
				f.Col, _ = strconv.Atoi(m[i])
			case "rule":
				f.Rule = m[i]
			case "severity":
				f.Severity = normalizeSeverity(m[i])
			case "message":
				f.Message = clip(m[i])
			}
		}
		out = append(out, f)
		last = len(out) - 1
	}
	if err := sc.Err(); err != nil {
		return nil, false, err
	}
	// Output with no match is a clean run only if the caller trusts the exit
	// code; the parser recognises it as "no findings" (ok) either way.
	return out, true, nil
}

// collapseWindow is how many distinct reports of one position a repeat is compared with: a tool restates a few, and
// thousands printed at one position stay linear.
const collapseWindow = 16

// CollapseRepeats drops a finding that repeats an earlier one: the same file, line, column, severity and rule, and
// a message equal to the other's or extending it after a space. That is a tool restating its errors in a summary
// (Maven prints every compile error twice, the first time with its symbol: and location: lines). The first position
// stays, with the longer message. Only a finding with a line and a column can repeat: without a column, two errors on
// one line read the same (javac through Gradle prints none). Console output only: a structured report lists each
// finding once.
func CollapseRepeats(fs []result.Finding) []result.Finding {
	type key struct {
		file, sev, rule string
		line, col       int
	}
	seen := map[key][]int{}
	out := make([]result.Finding, 0, len(fs))
next:
	for _, f := range fs {
		if f.Line > 0 && f.Col > 0 {
			k := key{f.File, f.Severity, f.Rule, f.Line, f.Col}
			for _, i := range seen[k] {
				if extends(out[i].Message, f.Message) || extends(f.Message, out[i].Message) {
					if len(f.Message) > len(out[i].Message) {
						out[i].Message = f.Message
					}
					continue next
				}
			}
			if len(seen[k]) < collapseWindow {
				seen[k] = append(seen[k], len(out))
			}
		}
		out = append(out, f)
	}
	return out
}

// extends reports whether long is short, or short followed by a space and more.
func extends(long, short string) bool {
	return strings.HasPrefix(long, short) && (len(long) == len(short) || long[len(short)] == ' ')
}

func normalizeSeverity(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "warning", "warn", "w":
		return "warning"
	case "note", "info", "information", "hint", "suggestion", "convention", "refactor":
		return "note"
	}
	return "error"
}
