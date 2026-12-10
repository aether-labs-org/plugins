# bmax performance and DX - design

Date: 2026-12-09. Source: the bmax performance audit (worktree `bmax-perf-audit`, prototypes uncommitted). Every number below
was measured in an ephemeral container (alpine/Debian, git 2.52-2.53, JDK 21, Gradle 9.9.3, Maven 3.9.16) unless it says
"estimated". Windows was not measured: Docker does not reproduce the cost of an MSYS2 fork.

## Intent

Two complaints started the audit: quality gates that take up to 20 minutes on JVM projects, and a bmax that is slow on
Windows with Git Bash "on every tool call, at the end of every turn, on commit and push". The aim is to remove the cost that
does not buy any checking, without making a gate pass where a fresh run would fail.

### Goals

- A gate pays for the checks it runs, not for bmax's own bookkeeping (git spawns, log processing, verification).
- A gate that already passed on the exact same state is not run a second time minutes later.
- The JVM templates use the build tools' own caches, so an unchanged module is not tested again.
- The agent sees what failed (file and line), not only that something failed.
- Windows cost is measured before and after, on a real Windows machine.

### Non-goals

- Running the scripts of a gate in parallel.
- A `pit` (mutation report) format: decided against for now (2026-12-09).
- Maven Daemon (mvnd), Develocity, any remote cache.
- Changing the workflow in `AGENTS.md` (run the fast gate before stopping, the slow gate before a push).

### Anti-goals (a failure even if it works)

- A reused PASS for a state that git sees differently: another HEAD, other staged content, other worktree content, another
  base.
- Weaker protection than today against a replaced bmax binary.
- A gate that skips work silently: reuse is always printed and can always be refused (`--fresh`).

## Constraints

- Protected files change only with the human's confirmation: both wrapper copies (`.agents/bin/bmax`,
  `plugins/baymax/bmax/bin/bmax`), both locks, `.agents/bmax.yml`, `.agents/githooks/`, agent settings, the guides, ADRs.
  The engine source (`cli/bmax/`) and the plugin templates are not protected.
- A plugin never references another plugin (`docs/architecture.md`).
- A release is a tag the human pushes (`cli/bmax/vX.Y.Z`); Baymax then writes the locks.
- `.agents/plans/bmax-windows-wrapper.md` is still active: v0.5.1 shipped the Windows binary, but both locks pin 0.5.0
  without a `windows-amd64` line. The release here completes that step.

## What the audit found

| # | Root cause | Where | Measured |
|---|---|---|---|
| J1 | The JVM template cleans before testing (`cleanTest`, `cleanCheckstyleMain`) because bmax refuses a report older than the run, so nothing is ever up to date | `bmax-jvm.yml`, `script.go` freshness check | Slow gate with no change: 23.5 s every time |
| J2 | `retries: 1` reruns the whole suite on a deterministic failure | `bmax-jvm.yml`, `script.go:279` | Real failure: 36.0 s vs 17.8 s (Gradle), 14.6 s vs 8.0 s (Maven) |
| J3 | Logs pass through regex redaction and reduction at about 5 MB/s, synchronously, so a verbose build is throttled | `redact.go`, `reduce.go`, `run.go:127` | 164 MB log: 34.1 s; Maven with 147 MB of test output: 33.9 s against 9.6 s direct |
| J4 | Maven has no up-to-date check | Maven | `mvn test` with no change: 25 s every time |
| W1 | The wrapper forks about 20 times and hashes the 4.7 MB binary on every call | `.agents/bin/bmax` | 33-37 ms per call, 13 external commands |
| W2 | `taskkill /T /F` after every process, on a pid that already exited (and may be reused) | `run.go:146`, `proc_windows.go:25` | Code reading |
| W3 | One git spawn per untracked file per script, per ADR, and 4-5 per script | `tree.go:56`, `guard.go:61`, `script.go:150` | 1000 untracked files: 6048 git, 7.1 s; 200 ADRs: 227 git |
| D1 | The agent runs the fast gate before stopping, then the Stop hook runs it again (only the hook records a green state) | `stop.go:101`, `AGENTS.md` | Structural |
| D2 | The agent runs the slow gate before a push, then the pre-push hook runs it again | `.agents/githooks/pre-push`, `AGENTS.md` | Structural: a 20 minute gate costs 40 |
| D3 | A build that writes a file not covered by `.gitignore` changes the tree fingerprint, so the Stop hook reruns the gate every turn | `stop.go:89` | 1.1 s every turn in the fixture |
| S1 | The secrets script scans the disk, git-ignored files included (`gitleaks detect --no-git`); the template allow-lists the ignored directories it knew about at setup | `bmax-jvm.yml` (and the other templates), `gitleaks.toml.tmpl` | A 200 MB jar in an unlisted ignored directory: 0.5 s becomes 14 s; a token in a local `.env` fails the gate |

Hypotheses refuted: the Gradle daemon survives bmax's process-group kill (it runs in its own session); the reports glob is
not a bottleneck (100k ignored files: 233 ms).

## Questions the human raised

**Why does bmax check ADRs, and is it needed?** The guard (`guard.go`) detects loosenings of the harness: changes that
would turn a gate green without better code. ADRs play two roles there. A loosening passes only when an ADR *added since
the base* names it, so a deliberate exception leaves a human-confirmed record. And an accepted ADR may not be edited or
deleted (only its status line may become `Superseded by NNNN`), so a past decision cannot be rewritten silently
(`protection.md`). The rule is cheap; the implementation was not: `acceptedADRs` read every accepted ADR at the base and in
the worktree, one git process each, whether it changed or not. The prototype batches the reads into one process; this
design goes further and examines only the ADRs in the diff against the base (part D). Recommendation: keep the rule.

**Why does bmax seem to check git-ignored files?** The engine does not: every file list it builds uses
`git ls-files --exclude-standard`. Two things do read them. The reports glob walks ignored directories on purpose, because
reports live in `build/` and `target/`; it costs about 2 µs per file. The secrets script is the real case. gitleaks 8.30.1
in `dir`/`detect --no-git` mode scanned a git-ignored `.env`, and a 200 MB binary in an ignored directory that is not
allow-listed costs 14 s. Its `git` modes see only what git sees (`--staged`: the staged content; `--pre-commit`: unstaged
changes to tracked files). Part F proposes the change.

**Can Maven cache executions?** Yes: the Apache Maven Build Cache Extension, 1.3.0, for Maven 3.9.0 or later, local by
default (`~/.m2/build-cache`). Measured on the 4-module fixture under the bmax slow gate:

| Configuration | No change | Leaf module edited | Root module edited |
|---|---|---|---|
| No extension (`mvn test`) | 24.2 s | - | - |
| Extension, `mvn test` | ERROR: the skipped tests leave a stale report | - | - |
| Extension, `mvn clean test` | Build breaks: a restored module has no classes, its dependents cannot resolve it | - | - |
| Extension, `mvn clean verify`, `surefire-reports` restored with `preserveTimestamps=false` | **2.5 s, PASS** | 8.9 s | 26.0 s |

Its hazard is Gradle's: with a test that reads a git-ignored file outside Maven's inputs (`FAIL_MARKER`), the cached run
passed in 2.4 s while a fresh run fails. The human already accepted that trade-off for Gradle.

**Is the wrapper needed?** Its jobs are needed somewhere: pin the bmax version per repository (`bmax.lock`), download the
right platform binary on first use with no install step, verify it against the lock, and give hooks and settings a stable,
committed entry point (ADR 0001, ADR 0003). A global install would lose the per-repository pin and the zero-install setup.
What it does not need is to be expensive: part E brings it from 33 ms to 5 ms per call on Linux with the same protection.
On Windows the remaining cost is starting the MSYS `sh` itself; whether calling the binary without the wrapper is worth
designing depends on the Windows measurement (part H), so it is deferred.

## Approaches considered

**Result reuse.** (1) Reuse a PASS on an identical state in every gate, git hooks included, for a short window. (2) The
same, except git hooks always run fresh: the last barrier stays fresh, but D2 remains (the slow gate twice before every
push). (3) Opt-in per gate in `bmax.yml`: existing repositories gain nothing until a protected file is edited.
**Chosen: (1)**, by the human, 2026-12-09. It first excluded security scripts; that made the Stop hook run the secrets
scan on every turn, which it skips today on an unchanged tree, so the human chose to reuse security scripts under the same
rules (2026-12-09).

A key from content alone (each file's blob, ignoring HEAD and the index) would hit more often, for example across a commit.
It was rejected: staging a file does not change the worktree, so a scanner that reads the staged content would be skipped
and a staged secret could be committed.

**Wrapper verification.** (1) A stamp that stays valid while the binary's ctime is older than the stamp; `cp -p` and
`touch` cannot set ctime back. (2) A full sha256 on every call, as today (30 ms after removing the forks). (3) A stamp
checked by mtime (the current prototype): 4 ms, but `cp -p` of another binary ran it (measured). **Chosen: (1)**, by the
human, 2026-12-09.

**Maven cache.** `clean verify` with the extension (measured above) against `test` without clean (stale reports, ERROR)
and `clean test` (broken multi-module build). Only `clean verify` works.

**Discarded.**
- Parallel scripts: the measured gain is small (about 0.8 s of gitleaks alongside a compile), and two Gradle runs in one
  project contend for locks and memory.
- Stopping a gate at the first failure: the agent then needs one round per failure.
- Merging compile and lint into one Gradle call: 38% faster, but compile errors stop being findings.
- Windows Job Objects: they risk killing the Gradle daemon and fix no observed problem.
- Retrying only on timeout, in the engine: it breaks repositories that rely on `retries` for flaky suites. The templates
  set `retries: 0` instead.
- PIT incremental history: the free implementation is gone; `withHistory` aborts with "no history plugin installed".

## Design

### A. Consolidate the prototypes (done in the worktree, tested)

| Change | Measured | Trade-off |
|---|---|---|
| Fingerprint hashes untracked files in one `git hash-object --stdin-paths` | 1000 untracked: 7062 ms → 190 ms; 6048 → 47 git | Identical hashes: the stored Stop state stays valid |
| Guard reads blobs through one `git cat-file --batch` | 200 ADRs: 426 ms → 134 ms; 227 → 25 git | No textconv on those reads (git show does not apply it to blobs either) |
| Redaction and reduction: a literal prefilter before the regexps; output written in 64 KB chunks | 164 MB log: 34.1 s → 1.7 s; Maven 147 MB: 33.9 s → 8.2 s | `output.log` lags while the run goes on; tests prove the output is identical |
| `getconf ARG_MAX` once per process; evidence pruned once per gate | small | none |
| Windows: no `taskkill` after a normal exit (timeouts still kill the tree) | removes one spawn per process | background children of a script are not killed on Windows, as before (the old call hit a dead pid) |
| `BMAX_TRACE=<file>` appends per-phase timings | diagnostic | none |

To add: flush the pending output at the end of a `Write` when 250 ms passed since the last flush, so a killed bmax loses
little of its log. No goroutine.

### B. Result reuse

**State of a gate**, computed once when the gate starts: HEAD, a digest of the index (`git ls-files -s -z`), the
worktree digest the fingerprint already computes (diff against HEAD plus untracked file hashes, with the diff taken without
external drivers or textconv filters, plus the content of files flagged skip-worktree or assume-unchanged, whose edits no diff
shows; before the first commit also the diff of the index against the work tree), and the base commit of the gate's `changes`
(`BMAX_GUARD_BASE` may be a ref: it enters the key as the commit it resolves to).

**The index of the commit.** A hook of `git commit -a` or `git commit <paths>` runs with `GIT_INDEX_FILE` pointing to a
temporary `index.lock`, not `.git/index`. bmax's own git calls see it (the key describes it), but `gitenv.Strip` removes it from
scripts, so a scanner of the staged content read the old index: a token reached HEAD, and that wrong PASS was then reused for a
later `git add` + `git commit`. Every script now receives `BMAX_GIT_INDEX_FILE`, the absolute path of the index bmax's git
calls use (the hook's, made absolute against the root, else the default index of the work tree), and `GIT_INDEX_FILE` itself
stays stripped (a git command a test runs elsewhere must never write into the commit's index). When the hook's index is not the
default one nothing is looked up or stored for that gate run, and `gate.Reusable` is false.

**Key of a script**: sha256 of the bmax version, OS and architecture, the gate state, the script id, the canonical JSON of
the resolved script configuration, the sorted list of files passed to it (when it receives files), and the path, size and
mtime of every `requires:` binary as `PATH` resolves it (a JDK or gitleaks upgrade invalidates the key).

**Stored**: `.agents/run/reuse.json`, a map from key to script id, run id and end time. The run's own `meta.json` also
records the key. Writes are atomic (temp file and rename) under the existing gate lock. Evidence pruning (today: the 50
newest runs, 200 MB) keeps the run behind the newest stored PASS of each script id, while it is valid: without that, a
5-script gate creates 6 runs and the evidence of a slow gate would be gone before the push.

**Used**: a gate (manual or from a hook) looks up each script before running it. A hit needs an entry younger than 24
hours whose run still exists, with status PASS and the same key in its `meta.json`. The script is reported as
`PASS (reused from run <id>, <age> ago)`, in text and JSON (`reused_from`). `bmax run <script>` always executes and stores nothing: only gates store a PASS (a lone run
would also have to key on arguments and environment the gate never sees). Its FAIL still forgets (below).

**Why 24 hours** (chosen by the human, 2026-12-09, over 30 minutes and no limit): the limit is not what keeps a reuse
correct; the key, `reuse: false` and `--fresh` are. It caps the age of a PASS against slow drift outside git: tests that
depend on the date, a new advisory, a `SNAPSHOT` or `:latest` image republished, a tool outside `requires:` updated. 30
minutes would rerun the slow gate whenever the human approves a push more than 30 minutes after the agent's run; no limit
would let a week-old PASS stand at push time. Cost: at most one rerun per state per day.

**Never reused**: scripts with `reuse: false` (new field, for scripts with external inputs such as integration tests or an
SCA scanner with its own advisory database; the guard treats removing it as a loosening); repositories with `.gitmodules`; a PASS obtained after a retry (it was flaky); anything when the gate
ran with `--fresh` or `BMAX_FRESH=1` (for example `BMAX_FRESH=1 git push`).

**Stop hook**: it skips when every script of the fast gate has a valid entry, instead of comparing with
`stop-state.json`'s green fingerprint. The failure relayed last stays remembered as today.

**Forgetting**: a failure, an error or a PASS that needed a retry, on a state a PASS was stored for, deletes that entry
(`reuse.Forget`, after every gate run, also under `--fresh`, and after `bmax run <script>`): a failure the key cannot see (a
file outside the repository, the clock, the network) must not leave the earlier PASS to be served by the next gate or by the
Stop hook.

**Protection**: the PreToolUse hook denies edits to `.agents/run/reuse.json`. A forged entry also needs a forged run
directory with a matching `meta.json`: friction with evidence, as the rest of the harness.

**What can still break it, and the containment**

| Scenario | Containment |
|---|---|
| A script reads git-ignored files (`.env`, `application-local.yml`) | `reuse: false`; `--fresh`; the 24 hour limit as a backstop. The secrets script no longer reads them (part F) |
| A new advisory published (SCA) | 24 hour limit; `reuse: false` on such a scanner |
| External services, network | `reuse: false` for such scripts |
| Slow drift: tests that depend on the date, `SNAPSHOT` or `:latest` republished | 24 hour limit |
| A tool upgraded outside the repository | `requires:` binaries in the key; a tool not declared there is not tracked (documented) |
| `JAVA_HOME` switched without changing `PATH` | Not in the key (the environment differs between hooks and the agent's shell and would prevent every hit); `--fresh`; 24 hour limit |
| Variables that change what a run selects or how it behaves (`PYTEST_ADDOPTS`, `MAVEN_ARGS`, `GRADLE_OPTS`, `JAVA_TOOL_OPTIONS`, ...) | Not in the key, for the same reason; run the gate with `--fresh` when they are set; 24 hour limit |
| A failure on a state with a stored PASS (a file outside the repository, the clock) | The failure forgets the PASS (`reuse.Forget`) |
| `git commit -a` / `git commit <paths>`: the hook's index is a temporary one | `BMAX_GIT_INDEX_FILE` for scripts; no lookup and no store under a non-default index |
| A flaky test passed by luck | A PASS after a retry is not stored; a first-try lucky PASS is reused while the state stays identical, 24 hours at most |
| A gate that changes the tree | Nothing is stored (part C) |
| Submodule with changes inside | No reuse when `.gitmodules` exists |

### C. Gate context computed once, and tree changes reported

The gate computes its state and its changed files once and filters them per script (`files:`). After each external script
it runs one `git status --porcelain=v2 -z --untracked-files=all` and compares with the start. If the tree changed, the
remaining scripts get a recomputed state and scope, no reuse entry is written for this gate run, and the gate prints a
warning naming up to ten changed paths ("add build outputs to .gitignore, or make the script not write"). This replaces
about five git processes per script with one, and turns D3 into a visible message.

### D. Guard limited to the diff

`git diff --name-only -z <base>` (worktree against the base, staged and unstaged, deletions included) runs once.
`acceptedADRs` examines only the accepted ADRs in that set, and `strictness` only the strictness files in it. A file
outside the diff is identical to the base, so the verdict cannot change; the existing guard tests must pass unchanged.
`adr_dir` is normalised when the configuration is read (a leading `./` and a trailing slash are dropped), so the prefix match
sees the paths git reports. The diff trusts git's stat cache: a same-size edit that restores the mtime (possible on Windows)
is not seen, which is friction with evidence, not a boundary (`protection.md`).

### E. Wrapper

The stamp keeps the expected sum and is trusted only while (1) it is newer than the binary, (2) its content equals the
lock's sum, and (3) `find "$cached" -cnewer "$stamp"` prints nothing. A `find` without `-cnewer` (busybox) prints an error,
which counts as "changed", so the wrapper verifies the full sum on every call: slow but safe. On Windows the wrapper calls
`/usr/bin/find` when it exists, so `C:\Windows\System32\find.exe` cannot shadow it. The stamp is also written after a fresh
download. Measured on Debian: 5 ms per call (was 33), 7 ms for the PreToolUse hook (was 35); `cp -p` and `touch -r` swaps
are refused. On alpine: 33 ms (full verification).

What the stamp does not stop: whoever can write the cache directory can rewrite the stamp and the binary together, so the
PreToolUse hook protects bmax's binary cache (`~/.cache/bmax`, `$XDG_CACHE_HOME/bmax`, `~/Library/Caches/bmax`,
`%LOCALAPPDATA%\bmax`) from the agent. On Windows the ChangeTime can be set through the native API (`touch` and `cp -p` cannot);
on a filesystem with coarse timestamps a swap in the same tick as the stamp is not seen.

The engine prototype lives in `cli/bmax/wrapper/bmax`; both protected copies change at release, with the human's
confirmation.

### F. Templates and catalog (Baymax plugin)

- **Gradle** (`bmax-jvm.yml`): test `./gradlew cleanTest test --build-cache --console=plain` with `retries: 0`; lint
  `./gradlew cleanCheckstyleMain checkstyleMain --build-cache --continue -q --console=plain`. The restored report has a fresh
  mtime, so the freshness check accepts it (measured: 23.5 s → 0.92 s with no change, 23.6 s → 6.6 s after a leaf edit).
  `stack-jvm.md` explains the hazard (tests must declare their inputs) and recommends the `org.gradle.test-retry` plugin
  for flaky tests. A PASS with a retried failure in the JUnit XML stays PASS in bmax: the exit code is the verdict. The
  configuration cache is not a default: the harness skill enables it only after a run with `--configuration-cache`
  succeeds.
- **Maven** (catalog alternatives): `mvn -B clean verify` with the build cache extension, `.mvn/extensions.xml` and
  `.mvn/maven-build-cache-config.xml` (`attachedOutputs` `surefire-reports`, `preserveTimestamps=false`);
  `-Dsurefire.rerunFailingTestsCount=1` with `retries: 0`. The extension applies to every Maven run (CI, IDE); to verify
  while building: keep it disabled in the configuration and enable it in the bmax command
  (`-Dmaven.build.cache.enabled=true`). If that does not work, the harness skill asks before enabling it for everyone.
- **Secrets** (all templates; chosen by the human, 2026-12-09): the commit gate runs `gitleaks git --staged` (the content staged
  for the commit; under `git commit -a` it reads the commit's temporary index through `GIT_INDEX_FILE="$BMAX_GIT_INDEX_FILE"`,
  see part B), the fast gate `gitleaks git --pre-commit` (unstaged changes to tracked files). Ignored files are never
  read, so the allow-list of ignored directories in `gitleaks.toml.tmpl` and its `discover.sh` input are no longer needed
  (the file stays for real exceptions). Gap, documented: a secret in a new untracked file is caught when it is staged, at
  the commit gate. To verify while building: the SARIF report flags in `git` mode. This repository's own `bmax.yml` changes
  only with the human's confirmation and an ADR naming `.agents/bmax.yml#secrets` (a narrower scan is a loosening).
- **Mutation** (`stack-jvm.md` row, still marked "unverified"): PIT 1.30.2 verified on Gradle and Maven. `threads` 4
  (PIT's default is 1: 61.9 s → 23.0 s; 16 threads gain 19% more for twice the memory, 1.6 → 3.0 GB). Changed classes
  only: `files:` hands the changed `.java` files to a small script that maps them to `targetClasses` and modules
  (18.9 s → 5.0 s). `failWhenNoMutations=false`, `retries: 0`, Gradle `--continue` (Maven `-fae` does not help when modules
  depend on each other). Never `withHistory`.
- **Reuse** (`gates.md`, `protection.md`): the reuse rules, `reuse: false` for integration and e2e scripts, and
  `reuse.json` among the protected files.

### G. Windows measurement

A calibration script (`cli/bmax/scripts/windows-calibrate.sh`) measures on the human's machine: an MSYS fork, a `sh` start,
a git spawn, `taskkill` on a dead pid, `bash -o pipefail -c true`, `find -cnewer`, the wrapper, the PreToolUse hook, the
fast gate, and the count of untracked files. It runs before the release (old binary) and after (new binary). Whether to
design a hook path that skips the wrapper and `bash` depends on what it shows.

### H. Release 0.6.0

Minor version: reuse changes behaviour. The human pushes `cli/bmax/v0.6.0`; the workflow publishes the three platforms;
with the human's confirmation, Baymax writes both locks (with `windows-amd64`) and copies the wrapper into both protected
locations. This also completes the pending step of `.agents/plans/bmax-windows-wrapper.md`. An ADR records result reuse,
because a gate can now pass without executing.

## Acceptance (measured, before → after)

- Wrapper ≤ 8 ms per call on Debian; `cp -p` and `touch -r` swaps refused (tests).
- A 10-script gate: at most one git process per script plus a constant.
- 1000 untracked files: ≤ 300 ms; 164 MB of log: ≤ 3 s.
- Stop hook after a passing `bmax gate fast` with no change: no script runs.
- Pre-push after a passing `bmax gate slow` with no change: no script runs; the output says "reused". The same after ten
  more Stop-hook gates (the evidence it points to is kept).
- An entry older than 24 hours is not reused (test with an injected clock).
- Staging a file after a PASS forces a new run (test). A `reuse: false` script is never reused (test). A gate that writes
  an untracked file stores nothing and names the file (test).
- Secrets: a token in a git-ignored `.env` does not fail the fast gate; a staged token fails the commit gate (tests).
- Guard verdicts unchanged on the existing tests; with 200 accepted ADRs and none edited, no ADR blob is read.
- JVM fixture: slow gate with no change ≤ 2 s (Gradle) and ≤ 4 s (Maven with the extension); a real failure costs one run.
- `go test ./...`, `go vet` (also `GOOS=windows`), `tests/bmax_test.sh`, `tests/bmax_wrapper_test.sh`,
  `tests/bmax_gitenv_test.sh`, the fast and slow gates.
- Windows: the calibration script before and after on the human's machine, or the result marked "not verified".

## Left to the builder

The order of the work, the test names, the exact JSON of `reuse.json`, the wording of messages, and how the per-script
evidence records the gate state.
