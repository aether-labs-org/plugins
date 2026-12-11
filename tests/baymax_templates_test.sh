#!/usr/bin/env bash
# baymax v0.5 templates: the bmax.yml of each stack validates and checks clean with the built bmax,
# settings.json matches the hook contract, the guides stay small, the git hooks are POSIX sh.
# shellcheck disable=SC2319  # "check ... $?" after a test is this suite's idiom (see baymax_helpers.sh)
set -uo pipefail
. "$(dirname "$0")/baymax_helpers.sh"
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
T="$REPO_ROOT/plugins/baymax/skills/harness/templates"
FX="$REPO_ROOT/tests/fixtures/baymax-v05"
W="$(mktemp -d)"; _bmax_tmps="$_bmax_tmps $W"
SHEBANG='#!/bin/sh'

# ------------------------------------------------------------------ static checks
# a file named CLAUDE.md or AGENTS.md is loaded by the agents as instructions (Claude Code imported templates/CLAUDE.md, whose @AGENTS.md
# pulled the placeholder AGENTS.md into the session): no template carries those names, at any depth
[ -z "$(find "$T" \( -name CLAUDE.md -o -name AGENTS.md -o -name GEMINI.md -o -name copilot-instructions.md \) -print)" ]; check "templates: no file named CLAUDE.md, AGENTS.md or another auto-loaded instructions file" $?
[ -f "$T/CLAUDE.md.tmpl" ] && [ -f "$T/AGENTS.md.tmpl" ]; check "templates: CLAUDE.md.tmpl and AGENTS.md.tmpl exist" $?
[ "$(cat "$T/CLAUDE.md.tmpl")" = "@AGENTS.md" ] && [ "$(wc -c < "$T/CLAUDE.md.tmpl" | tr -d ' ')" -eq 11 ]; check "CLAUDE.md.tmpl is exactly @AGENTS.md and a newline" $?
[ "$(wc -l < "$T/AGENTS.md.tmpl" | tr -d ' ')" -le 100 ]; check "AGENTS.md.tmpl is at most 100 lines" $?
[ "$(wc -l < "$T/nested-AGENTS.md" | tr -d ' ')" -le 100 ]; check "nested AGENTS.md template is at most 100 lines" $?
heads="$(grep -E '^## ' "$T/AGENTS.md.tmpl" | tr '\n' '|')"
[ "$heads" = "## Setup|## Commands|## Working|## Boundaries|## Before you finish|## Pointers|" ]; check "AGENTS.md sections in order: Setup, Commands, Working, Boundaries, Before you finish, Pointers" $?
grep -q 'sh .agents/bin/bmax setup' "$T/AGENTS.md.tmpl" && grep -qi 'ask the human whether to run the independent review' "$T/AGENTS.md.tmpl" && grep -q 'friction with evidence, not a security boundary' "$T/AGENTS.md.tmpl"; check "AGENTS.md: setup command, the review question and the declared limit" $?
! grep -rn '/baymax:' "$T" >/dev/null; check "no template contains /baymax:" $?
python3 -I -m json.tool "$T/settings.json" >/dev/null; check "settings.json parses" $?
python3 -I -c '
import json, sys
d = json.load(open(sys.argv[1]))["hooks"]
pre = d["PreToolUse"][0]
assert pre["matcher"] == "Write|Edit|MultiEdit|NotebookEdit|Bash", pre["matcher"]
cmd = pre["hooks"][0]
# round 3: the wrapper is found with CLAUDE_PROJECT_DIR (the session cwd can be in another repository); a missing wrapper
# answers ask / systemMessage and exits 0, never 2 (exit 2 blocks every tool call)
loc = "w=\"${CLAUDE_PROJECT_DIR:-$(git rev-parse --show-toplevel 2>/dev/null)}/.agents/bin/bmax\"; if [ -f \"$w\" ]; then exec sh \"$w\" hook "
assert cmd["command"].startswith(loc + "pre-tool-use; fi; printf ") and cmd["timeout"] == 10, cmd["command"]
stop = d["Stop"][0]["hooks"][0]
assert stop["command"].startswith(loc + "stop; fi; printf ") and stop["timeout"] == 120, stop["command"]
for c in (cmd["command"], stop["command"]):
    assert "\n" not in c and "exit 2" not in c
' "$T/settings.json"
check "settings.json: PreToolUse matcher, Stop entry, commands and timeouts match the hook contract" $?
for h in pre-commit commit-msg pre-push; do
  [ "$(head -1 "$T/githooks/$h")" = "$SHEBANG" ]; check "githooks/$h starts with the sh shebang" $?
  if command -v dash >/dev/null 2>&1; then dash -n "$T/githooks/$h"; else sh -n "$T/githooks/$h"; fi; check "githooks/$h is POSIX sh (dash -n)" $?
  [ -x "$T/githooks/$h" ]; check "githooks/$h is executable" $?
done
grep -q 'gate commit' "$T/githooks/pre-commit" && grep -q 'hook commit-msg "\$1"' "$T/githooks/commit-msg" && grep -q 'gate slow' "$T/githooks/pre-push"; check "githooks call the commit gate, the commit-msg hook and the slow gate" $?
for f in baymax-reviewer.claude.md baymax-reviewer.agent.md; do
  [ "$(head -1 "$T/$f")" = "---" ] && grep -q '^name: baymax-reviewer$' "$T/$f" && grep -q '^description: ' "$T/$f" && grep -q '^tools: ' "$T/$f" && grep -q 'docs/review.md' "$T/$f" && grep -q 'Change nothing' "$T/$f"; check "$f: frontmatter name/description/tools, applies docs/review.md, changes nothing" $?
done
grep -qi 'read-only' "$T/baymax-reviewer.claude.md" && grep -qi 'read-only' "$T/baymax-reviewer.agent.md"; check "reviewer definitions say the git commands are read-only" $?
for f in review.md adr.md adr-0001.md plan.md progress.md lessons.md pull_request_template.md gitignore.txt; do [ -s "$T/$f" ]; check "template $f exists" $?; done
grep -q '^\.agents/run/$' "$T/gitignore.txt"; check "gitignore.txt ignores .agents/run/" $?
grep -qx 'Status: active' "$T/plan.md" && grep -q '^Scope: ' "$T/plan.md" && grep -q '^## Acceptance' "$T/plan.md"; check "plan.md has Status, Scope and Acceptance" $?
grep -q '^Status: accepted' "$T/adr-0001.md" && grep -q '^Status: ' "$T/adr.md"; check "ADR templates carry a Status line" $?

# architecture templates: 3 tools x 4 styles
for st in hexagonal layered clean modular; do
  for f in "dependency-cruiser-$st.cjs" "import-linter-$st.toml" "archunit-$st.java"; do [ -s "$T/architecture/$f" ]; check "architecture/$f exists" $?; done
  if command -v node >/dev/null 2>&1; then node -e 'require(process.argv[1])' "$T/architecture/dependency-cruiser-$st.cjs"; check "dependency-cruiser-$st.cjs loads with node" $?; fi
  python3 -I -c 'import tomllib,sys;tomllib.load(open(sys.argv[1],"rb"))' "$T/architecture/import-linter-$st.toml"; check "import-linter-$st.toml parses as TOML" $?
done
grep -q 'classes_are_analysed' "$T/architecture/archunit-hexagonal.java"; check "archunit template keeps the guard rule that fails when no class is analysed" $?

# gitignore.txt: the narrow rule for a repository that ignored all of .claude/ (the commented lines, uncommented, versioned paths visible, the rest ignored)
gi="$W/gi"; mkdir -p "$gi"; (cd "$gi" && git init -q .)
grep '^#   ' "$T/gitignore.txt" | sed 's/^#   //' > "$gi/.gitignore"
[ "$(wc -l < "$gi/.gitignore" | tr -d ' ')" -eq 3 ] && grep -qxF '.claude/*' "$gi/.gitignore" && grep -qxF '!.claude/settings.json' "$gi/.gitignore" && grep -qxF '!.claude/agents/' "$gi/.gitignore"; check "gitignore.txt: the commented narrow rule is .claude/*, !.claude/settings.json, !.claude/agents/" $?
(cd "$gi" && ! git check-ignore -q --no-index .claude/settings.json && ! git check-ignore -q --no-index .claude/agents/baymax-reviewer.md); check "gitignore.txt narrow rule: settings.json and the reviewer agent are versioned" $?
(cd "$gi" && git check-ignore -q --no-index .claude/skills/x/SKILL.md && git check-ignore -q --no-index .claude/worktrees/w/f && git check-ignore -q --no-index .claude/settings.local.json); check "gitignore.txt narrow rule: skills, worktrees and local settings stay ignored" $?

# gitleaks.toml.tmpl: the secrets scripts run gitleaks in its git modes, which read only what git tracks or stages, so the
# file holds real exceptions only (no allowlist of ignored directories)
[ -s "$T/gitleaks.toml.tmpl" ]; check "template gitleaks.toml.tmpl exists" $?
python3 -I -c '
import sys, tomllib
d = tomllib.load(open(sys.argv[1], "rb"))
assert d["extend"]["useDefault"] is True, "without useDefault the default rules are lost and nothing is ever found"
assert "allowlists" not in d and "allowlist" not in d, "no active allowlist: git-ignored files are never read in the git modes"
' "$T/gitleaks.toml.tmpl"; check "gitleaks.toml.tmpl: valid TOML, extends the default rules, no active allowlist" $?
! grep -q 'ignored-dir' "$T/gitleaks.toml.tmpl"; check "gitleaks.toml.tmpl: no ignored-dir placeholder" $?
for st in typescript python jvm maven; do
  python3 -I -c '
import sys, re
t = open(sys.argv[1]).read()
def script(name):
    m = re.search(r"^  " + re.escape(name) + r":\n((?:    .*\n)+)", t, re.M)
    assert m, "script " + name
    return m.group(1)
for name, mode in (("secrets", "git --pre-commit"), ("secrets-staged", "git --staged")):
    body = script(name)
    assert "config: [.gitleaks.toml]" in body, name + " declares config: [.gitleaks.toml]"
    # the commit gate may run under git commit -a, whose index is not .git/index: bmax hands it over as BMAX_GIT_INDEX_FILE
    prefix = "GIT_INDEX_FILE=\"$BMAX_GIT_INDEX_FILE\" " if name == "secrets-staged" else ""
    assert "run: " + prefix + "gitleaks " + mode + " " in body, name + " runs " + prefix + "gitleaks " + mode
    assert "detect" not in body and "--no-git" not in body, name + " does not read the disk"
    assert "class: security" in body and "format: sarif" in body and "requires: [gitleaks]" in body, name
gates = dict(re.findall(r"^  (fast|commit): \{ scripts: \[([^\]]*)\]", t, re.M))
assert "secrets" in [x.strip() for x in gates["fast"].split(",")], "the fast gate runs secrets"
assert "secrets-staged" in [x.strip() for x in gates["commit"].split(",")], "the commit gate runs secrets-staged"
' "$T/bmax-$st.yml"; check "bmax-$st.yml: secrets (git --pre-commit, fast gate) and secrets-staged (git --staged, commit gate) declare config: [.gitleaks.toml]" $?
done
python3 -I -c '
import sys, re
t = open(sys.argv[1]).read()
def body(name):
    m = re.search(r"^  " + name + r":\n((?:    .*\n)+)", t, re.M)
    return m.group(1)
assert "./gradlew cleanTest test --build-cache --console=plain" in body("test"), "test uses the build cache"
assert re.search(r"^    retries: 0\b", body("test"), re.M), "a deterministic failure must not rerun the suite"
assert "cleanCheckstyleMain checkstyleMain --build-cache --continue" in body("lint"), "lint uses the build cache"
' "$T/bmax-jvm.yml"; check "bmax-jvm.yml: cleanTest and cleanCheckstyleMain with --build-cache, retries 0 on test" $?
python3 -I -c '
import sys, re
t = open(sys.argv[1]).read()
def body(name):
    m = re.search(r"^  " + name + r":\n((?:    .*\n)+)", t, re.M)
    assert m, name
    return m.group(1)
def field(name, key):
    m = re.search(r"^    " + key + r": (.*?)(?:   #.*)?$", body(name), re.M)
    return m.group(1).strip() if m else None
compile_, lint, test = body("compile"), body("lint"), body("test")
assert field("compile", "run") == "./mvnw -B -q test-compile", "compile runs test-compile, quiet"
assert field("lint", "run") == "./mvnw -B -q checkstyle:check -Dcheckstyle.violationSeverity=warning", "lint fails on warnings: checkstyle:check never fails on them by default"
assert "checkstyle:checkstyle" not in field("lint", "run"), "the report goal always exits 0"
assert field("test", "run") == "./mvnw -B test -Dsurefire.rerunFailingTestsCount=1", "test reruns only a failing test"
assert re.search(r"^    retries: 0\b", test, re.M), "a deterministic failure must not rerun the suite"
assert field("test", "reports") == "\"target/surefire-reports/TEST-*.xml\""
assert field("lint", "reports") == "\"target/checkstyle-result.xml\""
# the Maven pattern: the one of the compile fixture, with a drive letter
fx = open(sys.argv[2]).read().splitlines()[3]
m = re.search(r"^    pattern: \x27(.*)\x27$", compile_, re.M)
assert m and m.group(1) == fx, "compile pattern equals line 4 of the recorded fixture"
assert "(?:[A-Za-z]:)?" in fx
# files: only on compile and lint, and on both their glob holds the sources, the pom and .mvn
for name, b in (("compile", compile_), ("lint", lint)):
    g = field(name, "files")
    assert g and "**/*.java" in g and "pom.xml" in g and ".mvn/**" in g, name + " files: sources, pom, .mvn"
assert "checkstyle" in field("lint", "files"), "lint files: includes the Checkstyle configuration"
assert "**/lombok.config" in field("compile", "files"), "compile files: includes lombok.config, an input of the generated code"
assert "**/*.properties" in field("lint", "files"), "lint files: includes the resources Checkstyle checks by default"
for name in ("test", "secrets", "secrets-staged", "memory", "merge-check", "commit-message"):
    m = re.search(r"^  " + name + r":(.*\n(?:    .*\n)*)", t, re.M)
    assert m and not re.search(r"^\s+files:", m.group(1), re.M), name + " has no files:"
assert "pass_files: false" in compile_ and "pass_files: false" in lint and "pass_files: false" in test
for name, b in (("compile", compile_), ("lint", lint), ("test", test)):
    assert ".mvn/maven.config" in b and ".mvn/jvm.config" in b, name + " watches the Maven configuration"
' "$T/bmax-maven.yml" "$REPO_ROOT/cli/bmax/testdata/formats/errorformat/maven-compiler-3.15.0.cmd"; check "bmax-maven.yml: quiet test-compile, Checkstyle at warning severity, Surefire reruns, the recorded Maven pattern, files: only on compile and lint, config: on the Maven configuration" $?
python3 -I -c '
import sys
a = open(sys.argv[1]).read(); b = open(sys.argv[2]).read()
assert "bmax-maven.yml" in a.splitlines()[0], "bmax-jvm.yml links the Maven template on its first line"
assert "bmax-maven.yml" in b[:3000], "stack-jvm.md links the Maven template at the top"
' "$T/bmax-jvm.yml" "$REPO_ROOT/plugins/baymax/skills/harness/references/stack-jvm.md"; check "bmax-jvm.yml and stack-jvm.md point at bmax-maven.yml" $?
grep -q 'bmax-maven.yml' "$REPO_ROOT/plugins/baymax/skills/harness/references/rounds.md"; check "rounds.md lists the Maven template" $?
grep -q 'gitleaks.toml' "$T/adr-0001.md"; check "adr-0001.md has a line for the secrets allowlist" $?
GL="$(command -v gitleaks || true)"; [ -z "$GL" ] && [ -x "$HOME/.local/bin/gitleaks" ] && GL="$HOME/.local/bin/gitleaks"
if [ -n "$GL" ]; then
  # the pitfall of the disk mode: detect --no-git reads git-ignored files too
  g="$W/gl"; mkdir -p "$g/build" "$g/.claude/worktrees/w" "$g/src"
  fake='const k = "AKIAIOSFODNN7EXAMPLQ";' # gitleaks:allow (fake key: this test checks that gitleaks finds it)
  printf '%s\n' "$fake" > "$g/build/a.js"; printf '%s\n' "$fake" > "$g/.claude/worktrees/w/b.js"; printf '%s\n' "$fake" > "$g/src/c.js"
  printf 'build/\n.claude/worktrees/\n' > "$g/.gitignore"
  (cd "$g" && git init -q .)
  files() { python3 -I -c 'import json,sys; print(" ".join(sorted({x["File"] for x in json.load(open(sys.argv[1]))})))' "$1"; }
  (cd "$g" && "$GL" detect --no-git --no-banner --redact --report-format json --report-path "$W/gl0.json" >/dev/null 2>&1)
  [ "$(files "$W/gl0.json")" = ".claude/worktrees/w/b.js build/a.js src/c.js" ]; check "gitleaks ($("$GL" version)) detect --no-git reports the secret in ignored directories too (the pitfall the git modes avoid)" $?

  # the git modes the templates use, with the template's .gitleaks.toml: ignored files are never read, staged content is
  g2="$W/gl2"; mkdir -p "$g2"
  (cd "$g2" && git init -q . && git config user.email t@t && git config user.name t && cp "$T/gitleaks.toml.tmpl" .gitleaks.toml \
    && printf '.env\nbuild/\n' > .gitignore && printf 'x\n' > a.txt && git add -A && git commit -q -m seed)
  tok="$(python3 -I -c 'import secrets, string; print("".join(secrets.choice(string.ascii_letters + string.digits) for _ in range(40)))')"
  mkdir -p "$g2/build"
  printf 'aws_secret_access_key = "%s"\n' "$tok" > "$g2/.env"; cp "$g2/.env" "$g2/build/leak.txt"
  (cd "$g2" && "$GL" git --pre-commit --no-banner --redact --report-format sarif --report-path "$W/gl-pre.sarif" >/dev/null 2>&1); rc=$?
  [ "$rc" -eq 0 ] && [ -s "$W/gl-pre.sarif" ]; check "gitleaks git --pre-commit: a token in a git-ignored .env does not fail, and the SARIF report is still written" $?
  (cd "$g2" && "$GL" git --staged --no-banner --redact --report-format sarif --report-path "$W/gl-st0.sarif" >/dev/null 2>&1); rc=$?
  [ "$rc" -eq 0 ] && [ -s "$W/gl-st0.sarif" ]; check "gitleaks git --staged: nothing staged is a pass with a SARIF report" $?
  printf 'aws_secret_access_key = "%s"\n' "$tok" > "$g2/src.txt"; (cd "$g2" && git add src.txt)
  (cd "$g2" && "$GL" git --staged --no-banner --redact --report-format sarif --report-path "$W/gl-st1.sarif" >/dev/null 2>&1); rc=$?
  n="$(python3 -I -c 'import json,sys; print(len(json.load(open(sys.argv[1]))["runs"][0]["results"]))' "$W/gl-st1.sarif")"
  [ "$rc" -eq 1 ] && [ "$n" -ge 1 ]; check "gitleaks git --staged: the same token staged in a tracked file fails (exit 1, a SARIF result)" $?
  (cd "$g2" && git commit -q -m src && printf 'aws_secret_access_key = "%s"\n' "$tok" > a.txt)
  (cd "$g2" && "$GL" git --pre-commit --no-banner --redact --report-format sarif --report-path "$W/gl-pre1.sarif" >/dev/null 2>&1); rc=$?
  [ "$rc" -eq 1 ]; check "gitleaks git --pre-commit: the token in an unstaged edit of a tracked file fails (exit 1)" $?
else
  [ -n "${CI:-}" ] && fail "templates: gitleaks is required in CI" || echo "  skip gitleaks git-mode fixture: gitleaks not installed"
fi

# ------------------------------------------------------------------ the built bmax validates and checks each stack
if ! command -v go >/dev/null 2>&1; then
  if [ -n "${CI:-}" ]; then fail "templates: go is required in CI"; finish; fi
  echo "  skip templates: go not installed (bmax not built)"; finish
fi
BMAX="$W/bmax"
(cd "$REPO_ROOT/cli/bmax" && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$BMAX" .) 2>&1 | cat
[ "${PIPESTATUS[0]}" -eq 0 ]; check "bmax builds" $?
[ -x "$BMAX" ] || finish

# the commit gate under git commit -a and git commit <paths>: git hands the hook an index that is not .git/index, and a
# scanner reading .git/index sees the old content (a token reached HEAD, and that PASS was then reused for the
# next commit). Each template's own secrets-staged script runs in a temporary repository whose pre-commit hook runs
# bmax gate commit. The bmax under test is BMAX_BIN, else the one built above.
GLC="$(command -v gitleaks || true)"; [ -z "$GLC" ] && [ -x "$HOME/.local/bin/gitleaks" ] && GLC="$HOME/.local/bin/gitleaks"
if [ -n "$GLC" ]; then
  BMC="${BMAX_BIN:-$BMAX}"
  for st in typescript python jvm maven; do
    c="$W/commit-$st"; mkdir -p "$c/.agents" "$c/.gitleaksbin"
    ln -s "$GLC" "$c/.gitleaksbin/gitleaks"
    python3 -I - "$T/bmax-$st.yml" "$c/.agents/bmax.yml" <<'PY'
import re, sys
t = open(sys.argv[1]).read()
m = re.search(r"^  secrets-staged:\n((?:    .*\n)+)", t, re.M)
assert m, "secrets-staged"
open(sys.argv[2], "w").write("version: 1\nguides: []\nscripts:\n  secrets-staged:\n" + m.group(1) + "gates:\n  fast: { scripts: [guard], changes: worktree }\n  commit: { scripts: [guard, secrets-staged], changes: staged }\n  slow: { scripts: [guard], changes: branch }\n")
PY
    cp "$T/gitleaks.toml.tmpl" "$c/.gitleaks.toml"
    printf '.agents/run/\n.gitleaksbin/\n' > "$c/.gitignore"; printf 'hello\n' > "$c/app.txt"
    (cd "$c" && git init -q . && git config user.email t@t && git config user.name t && git config commit.gpgsign false \
      && git add -A && git commit -q --no-verify -m seed)
    printf '#!/bin/sh\nexec "%s" gate commit\n' "$BMC" > "$c/.git/hooks/pre-commit"; chmod +x "$c/.git/hooks/pre-commit"
    tok="$(python3 -I -c 'import secrets, string; print("".join(secrets.choice(string.ascii_letters + string.digits) for _ in range(40)))')"
    leak() { printf 'aws_secret_access_key = "%s"\n' "$tok" >> "$c/app.txt"; }
    head0="$(cd "$c" && git rev-parse HEAD)"
    leak
    (cd "$c" && PATH="$c/.gitleaksbin:$PATH" git commit -q -am "leak via -a" >/dev/null 2>&1); rc=$?
    [ "$rc" -ne 0 ] && [ "$(cd "$c" && git rev-parse HEAD)" = "$head0" ]; check "$st: git commit -am with a token only in the work tree is refused and HEAD does not move" $?
    (cd "$c" && git add app.txt && PATH="$c/.gitleaksbin:$PATH" git commit -q -m "leak staged" >/dev/null 2>&1); rc=$?
    [ "$rc" -ne 0 ] && [ "$(cd "$c" && git rev-parse HEAD)" = "$head0" ]; check "$st: the same token after git add + git commit is refused (no wrong PASS reused)" $?
    (cd "$c" && git reset -q && git checkout -q -- app.txt && printf 'more\n' >> app.txt \
      && PATH="$c/.gitleaksbin:$PATH" git commit -q -am "clean" >/dev/null 2>&1); rc=$?
    [ "$rc" -eq 0 ] && [ "$(cd "$c" && git rev-parse HEAD)" != "$head0" ]; check "$st: a clean git commit -am passes" $?
  done
else
  [ -n "${CI:-}" ] && fail "templates: gitleaks is required in CI" || echo "  skip commit-gate fixture: gitleaks not installed"
fi

# every builtin bmax knows is described in references/gates.md with its with: keys (bmax schema config is the source)
GATES_MD="$REPO_ROOT/plugins/baymax/skills/harness/references/gates.md"
"$BMAX" schema config > "$W/config.schema.json"
python3 -I - "$W/config.schema.json" "$GATES_MD" <<'PY'
import json, sys
schema = json.load(open(sys.argv[1]))
text = open(sys.argv[2]).read()
with_ = schema["$defs"]["with"]
assert len(with_) >= 13, sorted(with_)
for name, w in sorted(with_.items()):
    row = next((l for l in text.splitlines() if l.startswith("| `" + name + "` |")), None)
    assert row, "gates.md has no row for builtin " + name
    for key in w["properties"]:
        assert key in row, f"gates.md row of {name} lacks the key {key}"
    assert w["description"] and w["examples"], name
PY
check "bmax schema config describes every builtin's with:, and references/gates.md has a row naming each builtin and its keys" $?

for stack in typescript python jvm maven; do
  r="$W/$stack"; mkdir -p "$r"; cp -R "$FX/$stack/." "$r/"
  mkdir -p "$r/.agents" "$r/docs" "$r/.claude/agents" "$r/.github/agents"
  cp "$T/bmax-$stack.yml" "$r/.agents/bmax.yml"
  cp "$T/AGENTS.md.tmpl" "$r/AGENTS.md"; cp "$T/CLAUDE.md.tmpl" "$r/CLAUDE.md"
  cp "$T/review.md" "$r/docs/review.md"
  cp "$T/baymax-reviewer.claude.md" "$r/.claude/agents/baymax-reviewer.md"
  cp "$T/baymax-reviewer.agent.md" "$r/.github/agents/baymax-reviewer.agent.md"
  cp "$T/settings.json" "$r/.claude/settings.json"
  cp "$T/gitignore.txt" "$r/.gitignore"
  (cd "$r" && git init -q . && git config user.email t@t && git config user.name t && git add -A && git commit -q -m "seed")
  out="$(cd "$r" && "$BMAX" validate 2>&1)"; rc=$?
  [ "$rc" -eq 0 ] && [ -z "$out" ]; check "$stack: bmax-$stack.yml passes bmax validate" $?
  [ "$rc" -eq 0 ] || printf '%s\n' "$out"
  out="$(cd "$r" && "$BMAX" check 2>&1)"; rc=$?
  extra="$(printf '%s\n' "$out" | grep '^warn ' | grep -vE '^warn (githooks-inactive|script-unavailable):' || true)"
  [ "$rc" -eq 0 ] && [ -z "$extra" ]; check "$stack: bmax check reports only githooks-inactive and script-unavailable" $?
  [ -z "$extra" ] || printf '%s\n' "$extra"
  printf '%s\n' "$out" | grep -q '^warn githooks-inactive:'; check "$stack: githooks-inactive is reported until bmax setup runs" $?
done

finish
