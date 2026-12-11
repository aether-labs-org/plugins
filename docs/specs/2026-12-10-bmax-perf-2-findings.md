# bmax performance, second pass - findings and plan

Date: 2026-12-10. Subject: bmax 0.6.0 (`origin/main` 7b01094) and the Baymax harness wiring, after the first pass
(`2026-12-09-bmax-perf-design.md`). The two complaints (JVM gates up to 20 minutes; Windows + Git Bash slowness) were
seen on **0.5.x**, before 0.6.0 shipped.

Method. Every number was measured in an ephemeral container (`--rm`): Debian trixie, git 2.47.3, dash as `sh`, 16 host
cores; the JVM fixture in `maven:3.9-eclipse-temurin-21` (JDK 21.0.12, Maven 3.9.16) limited to 4 CPUs and 8 GB.
Process counts come from `strace -f` (execve starts), git time from `GIT_TRACE2_EVENT`, bmax phases from `BMAX_TRACE`.
Windows was **not** measured: Docker does not reproduce the cost of an MSYS2 fork, so the Windows section is a
projection from process counts, marked as such. The benchmark scripts and fixtures stayed local (`cli/bmax/dist/bench/`,
git-ignored) and are not committed: this document keeps their method and results.

## 1. Where the time went on 0.5.x, and what 0.6.0 already removed

Repository of 50 000 tracked and 1 000 untracked files, 40 ADRs, the Baymax `fast` gate (guard, secrets, three cheap
scripts):

| Path | 0.5.0 | 0.6.0 |
| --- | --- | --- |
| Wrapper alone (`bmax version`) | 16 ms, 14 processes | 7 ms, 4 processes |
| PreToolUse hook, whole chain from `settings.json` | 18 ms, 16 processes | 9-10 ms, 6 processes |
| `gate fast` | 7.2 s, 5 106 processes (5 000 `git hash-object`) | 0.72 s, 20-33 git |
| Stop hook after an edit | 8.65 s, 6 092 git | 0.96 s, 47 git (934 ms of git) |
| Stop hook, nothing changed | 1.39 s, 1 005 git | 0.29 s, 15 git |

So the "slow on every turn" of 0.5.x was mostly one `git hash-object` process per untracked file, paid by every
fingerprint, several times per gate; on Windows each of those is a process creation. 0.6.0 batched it. What remains in
0.6.0 is a constant, not a per-file cost, and it is what this pass attacks.

## 2. Bottlenecks left in 0.6.0 (proven), and the prototype

### B1 - The Stop hook reads the git state twice

`hook/stop.go:88` calls `gate.Reusable`, which captures the state (`gate/gate.go:205`); when the answer is "run", it
calls `gate.Run` (`stop.go:97`), which captures it again (`gate.go:118`). Both captures describe the same tree, a few
milliseconds apart.

Prototype (a): `gate.RunUnlessReusable` takes the gate lock, captures the state once, answers the reuse question on it
and, when the gate must run, runs it on that same state before releasing the lock. No other gate can change the tree
between the check and the run, so the state is never stale. Behaviour change: 0.6.0 checked reuse without the lock; the
Stop hook now waits for a gate that is already running (up to `gate.LockWait`, 30 s) even when it would end up reusing.
Tests: `gate/precapture_test.go` (one status fewer; the state is read under the lock: a file written while another gate
holds it is seen), `hook/reuse_test.go` `TestStopRunsTheGateOnTheStateItChecked` (two statuses with `--branch` per Stop
that runs the gate, against three).

### B2 - One capture scans the work tree about four times

`tree.Fingerprint` (0.6.0 `tree/tree.go:41-111`) runs `rev-parse --is-inside-work-tree`, `rev-parse HEAD`,
`git diff HEAD --binary` (reads and diffs every changed file), `ls-files -v --cached --others` (a full untracked walk),
a hash of the untracked files; then `Capture` (`tree.go:227`) runs `ls-files -s`, `merge-base`, and the changed-file
list (`scope.Changed`: another `diff` and another `ls-files --others` walk). Large repository, Stop after an edit:
`git status` x5 (329 ms), `ls-files` x10 (252 ms), `diff` x7 (215 ms), `rev-parse` x17.

Prototype (b): one `git status --porcelain=v2 -z --branch --untracked-files=all` gives HEAD, every changed record
(with the index blob id and modes) and every untracked path; one `ls-files -s -v -z` gives the index digest and the
skip-worktree / assume-unchanged entries; one batched `hash-object --stdin-paths` hashes only the work-tree content git
does not already name (unstaged and untracked files, hidden entries). The changed-file lists for the three bases are
derived from the same records; the branch base adds one tree-to-tree `diff --name-only` only when the base is behind
HEAD. The state key moves on any content, mode, staging or HEAD change: the content of every path git reports, and of
every conflicted path, is read from disk (`Lstat`; a symlink by its target text, never followed). Also: `hash-object`
resumes after an unreadable file instead of falling back to one process per file, gives a path that starts with `"` or
holds a newline its own process (`--stdin-paths` would unquote it), and skips an untracked nested repository (`dir/`).
Tests: `tree/snapshot_test.go` (changed lists identical to `scope.Changed` for every base, including unborn HEAD with a
guard base, a branch with commits, a file staged then reverted, a submodule with only untracked files; `Status` and the
capture print the same records, rename and conflict included; one status and no diff per capture; the key moves on
eight kinds of change, on an edit of a conflicted file deleted by the other side, on a symlink retarget and on files
named with a quote; resume; nested repository). The three process-count tests fail on the 0.6.0 `tree.go` and pass on
the prototype.

### B3 - Every external script is followed by a status, every PASS by a fingerprint

`gate.go:137` runs `git status` after each external script (it is how bmax notices a script that wrote to the tree), and
`gate.go:193` (`storable`) fingerprints again before storing PASSes. Both are kept: they buy correctness. The prototype
only makes them cheaper (the same single status; the fingerprint is the snapshot above).

### B4 - The 0.6.0 state key moves when git abbreviates object names differently

Found while checking an anomaly of the benchmark: a third `gate fast` with no change ran everything again. The 0.6.0
fingerprint hashes the text of `git diff HEAD --binary`, whose `index 7907a2f..9ab3128` lines carry abbreviated object
names. With `core.abbrev=auto` (the default) the length follows the number of objects in the repository; it went from 7
to 8 hex digits when the background `git gc --auto` started by the 50 000-file commit packed 50 517 loose objects
(`git count-objects -v`: `count: 50517` before, `in-pack: 50517` after). The key moved with no file changed: the gate
running at that moment did not store its PASSes (`storable` saw a different fingerprint at the end, `gate.go:193`), and
the next one found nothing to reuse. It happens whenever the repository crosses an abbreviation threshold or is
repacked: rare, harmless for correctness (no false PASS), but it throws away every stored PASS and makes the Stop hook
run the gate. 0.5.x's `stop-state.json` green fingerprint used the same `diff HEAD` text.

The prototype is immune: porcelain v2 prints full object names. Test: `TestFingerprintIndependentOfAbbreviation`
(fails on the 0.6.0 `tree.go`: the digest changes between `core.abbrev=7` and `12`; passes on the prototype).

### Measured: 0.6.0 vs prototype

Same container and repositories as section 1, but a separate run from it (which is why the 0.6.0 column differs a
little from section 1's: 699 against 720 ms, 935 against 960 ms); median of 25 runs for the hooks, single runs for the
gates (they move by less than 5% between runs), git counts and time from `GIT_TRACE2_EVENT`. These numbers were taken
before the review fixes of section 2 (conflicted paths and symlinks read from disk, the lock held from the check to the
run); those add one `Lstat` per reported path and no process.

| Path, repository of 50 000 tracked + 1 000 untracked | 0.6.0 | prototype | change |
| --- | --- | --- | --- |
| `gate fast` after an edit | 699 ms, 33 git (664 ms) | 569 ms, 22 git (539 ms) | -19% |
| `gate fast` again, everything reused | 390-398 ms | 238-244 ms | -38% |
| Stop hook after an edit (runs the fast gate) | 935 ms, 47 git (917 ms) | 576 ms, 22 git (533 ms) | -38% |
| Stop hook, nothing changed (reuses) | 281 ms, 15 git (247 ms) | 131 ms, 6 git (113 ms) | -53% |
| The capture itself (`BMAX_TRACE` span) | 262-286 ms | 117-129 ms | -55% |
| PreToolUse hook | 9 ms, 6 processes | 9 ms, 6 processes | unchanged |

| Same paths, small repository (200 tracked, 10 untracked) | 0.6.0 | prototype |
| --- | --- | --- |
| `gate fast` after an edit / again | 83 / 43 ms | 58 / 26 ms |
| Stop hook after an edit / nothing changed | 101 / 35 ms | 58 / 19 ms |

What is left in the prototype's 539 ms of git, large repository: five `git status` (312 ms: the capture, one after each
of the three external scripts, the final fingerprint), the guard's `cat-file` (78 ms), `ls-files` (67 ms), `diff`
(44 ms: the guard's), `hash-object` (30 ms). The status after each script is the next target (section 5).

### Behaviour kept

The evidence, the verdicts and the reuse rules are unchanged. The changed-file lists are those of `scope.Changed`,
with two known differences: files under `.agents/run/` when that directory is not git-ignored are left out (the
snapshot excludes bmax's own evidence, as the 0.6.0 fingerprint already did), and a symlink staged and then set back to
its HEAD target is still listed. The state key changes format (the digest is now over status records), which costs one
run without reuse after the upgrade - the key already includes the bmax version, so an upgrade never reused anyway.
The Stop hook now holds the gate lock from the reuse check to the end of the run (B1). `TestFingerprintSameHashAsPerFile`
compares the batched hashing with a reference rebuilt for the new format (status records plus one `hash-object` per
file): it still checks the batching, but the reference now follows the snapshot's algorithm instead of being
independent of it. The full Go suite passes (`go test ./...`), `go vet` on linux, windows and darwin.

### Instrumentation

`BMAX_TRACE=<file>` now has a span for every git process bmax starts (`git <subcommand>`: `tree`, `scope`, `root`,
`gitenv`, the guard's `cat-file`), next to the existing phase spans. Off, a span is one nil check.

## 3. JVM: Maven single module + Spring Boot

**Where 20 minutes can come from on 0.5.x** (from the code and the first pass, not reproduced on the user's project):
the 0.5.x JVM template had `retries: 1`, which reruns the whole suite on any failure, deterministic ones included
(J2: a 10-minute failing suite costs 20); `cleanTest`/`clean` forced a full rerun when nothing changed (J1, fixed in 0.6
by reuse and the build cache); and the suite itself ran serially in one JVM. bmax's own share of a JVM gate is small:
`bmax gate slow` with `mvn -B test` took 40.5 s against 40.2 s for the bare `mvn -B test` (+0.3 s: guard, merge-check,
the JUnit report parse).

**Fixture.** Spring Boot 3.5.0, one Maven module, Java 21: 150 services, controllers and records; a startup bean that
spends ~1.5 s of CPU per context; 16 `@SpringBootTest` classes and 24 unit classes, 120 tests. Two variants of the same
tests: *hostile*, where each Spring test class declares its own `@MockitoBean` (16 distinct contexts, a common pattern),
and *friendly*, where they extend one base class (one context). Container: 4 CPUs, 8 GB. Every measure runs after a
one-line source edit (so nothing can be reused), median of 2 (within 2% of each other; mvnd shows its first and its warm call apart); peak memory is the summed RSS of
the JVMs, sampled every 200 ms.

Fast gate pieces (what the Stop hook runs after an edit):

| Command | Time | Peak RSS |
| --- | --- | --- |
| `mvn -B -q compile test-compile` | 3.3 s | 0.25 GB |
| `mvn -B -q checkstyle:checkstyle` | 3.9 s | 0.27 GB |
| both, as two scripts | 7.3 s | |
| both goals in one `mvn` call | 5.7 s (-21%) | 0.45 GB |
| compile with `MAVEN_OPTS="-XX:TieredStopAtLevel=1 -XX:+UseSerialGC"` | 2.8 s (-15%) | 0.19 GB |
| mvnd 1.0.2, compile / checkstyle, daemon warm | 1.0 s / 0.7 s (-70% / -82%) | 0.3 GB, resident |
| mvnd, first call (daemon start) | 1.8 s / 2.5 s | |

Slow gate test after an edit:

| `mvn -B ...` | hostile (16 contexts) | friendly (1 context) | Peak RSS |
| --- | --- | --- | --- |
| `test` | 76.8 s | 40.2 s | 0.5-0.6 GB |
| `clean verify` | 77.1 s | 40.9 s | same |
| `test -DforkCount=1C -DreuseForks=true` (4 forks) | 40.4 s | 25.1 s (4 contexts: one per fork) | 1.2-1.3 GB |
| `test`, JUnit 5 classes concurrent (`parallel.enabled=true`, `mode.default=same_thread`, `mode.classes.default=concurrent`) | 45.8 s | 16.8 s | 0.5-0.7 GB |
| `test`, `argLine` `-XX:TieredStopAtLevel=1 -XX:+UseSerialGC` | 77.0 s | 40.4 s | 0.45-0.55 GB |
| JUnit parallel + those flags | 44.5 s | 16.2 s | 0.45-0.55 GB |
| mvnd `test` | | 37.8 s | |

Reading:

- **The suite's shape dominates, not bmax nor Maven.** Context-cache hygiene alone: 76.8 to 40.2 s (-48%). With
  classes in parallel on top: 16.8 s (-78% from the hostile serial run). A real Spring context (JPA, Flyway, a
  container) costs seconds more than the fixture's, so the hostile pattern weighs more in a real project, not less.
- **Parallel classes beat forks** with one context: same memory, 16.8 s against 25.1 s, because forks start one context
  each. Forks win only when the contexts cannot be shared (hostile: 40.4 s against 45.8 s), at twice the memory.
  The price of parallel classes is correctness: tests that share mutable state (the mocks of a shared context, rows in
  a shared database, statics) become flaky. `mode.default=same_thread` keeps the methods of a class sequential, which
  is the safe half.
- **`clean verify` against `test`:** +0.3-0.7 s here, because the fixture compiles in 3 s. On a large module `clean`
  recompiles everything; `test` relies on Maven's incremental compile, which can leave a deleted class in
  `target/classes`. With the build cache extension the shape must stay `clean verify` (`stack-jvm.md`: `mvn test` with
  it leaves a stale report); without it, the gate can run `test`, with CI keeping `clean verify`.
- **JVM flags:** -15% on the Maven JVM of a compile, nothing on the tests (the fixture's work is a CPU loop that wants
  C2; a classloading-heavy real context may behave differently - not shown here, so not a recommendation).
- **mvnd** cuts the fast gate by 70-80% once warm, and little on tests (37.8 s against 40.2 s: Surefire forks its own JVM). It keeps a 0.3 GB
  daemon alive between turns and can serve a stale plugin state; it was a non-goal of the first pass (decision of
  2026-12-09) and stays the human's call.
- **One Maven call for compile and lint** saves one JVM start and one project-model build per turn (-1.5 s, -21%), at
  the cost of one result for two checks.

## 4. Windows + Git Bash (projection, not measured)

On Windows a process creation is the unit of cost: an MSYS2 process (`sh`, `bash`, `find`, a `$(...)` subshell) pays
the Cygwin fork emulation; a native one (`bmax.exe`, `git.exe`) pays `CreateProcess` and the antivirus scan. Docker
measures neither, so the model is: **time = N_msys x c_msys + N_native x c_native + the work itself**, with the
process counts measured above (strace, Linux) and the two unit costs left as unknowns until
`cli/bmax/scripts/windows-calibrate.sh` runs on a Windows machine (rows `fork: sh -c :`, `fork: find -cnewer`,
`fork: bash -o pipefail -c true` for c_msys; `fork: git rev-parse HEAD` for c_native). That run is the measurement
still owed; it was never done for 0.6.0 either.

Process counts per path (the hook's own `bash`, which Claude Code starts anyway, left out):

| Path | 0.5.0 | 0.6.0 | prototype |
| --- | --- | --- | --- |
| PreToolUse (every Write, Edit, Bash call) | ~15 MSYS (`tr` x3, `uname` x2, `sed` x2, `head` x2, `sha256sum` of the binary, `dirname`, `cut`, `sh`) + 2 native | 3 MSYS (`sh`, the `$(find)` subshell, `find`) + 2 native | same as 0.6.0 |
| Stop, nothing changed | ~15 MSYS + 1 006 native | 3 MSYS + 16 native | 3 MSYS + 7 native |
| Stop after an edit (fast gate runs) | ~15 MSYS + 6 093 native + scripts | 3 MSYS + 48 native + scripts | 3 MSYS + 23 native + scripts |
| Each external script of a gate | 1 MSYS `bash -o pipefail -c` + what the script starts | same | same |

With illustrative unit costs (an assumption to show the shape, not a measurement: c_msys 15-60 ms, c_native 5-25
ms), a PreToolUse call cost 0.3-1 s on 0.5.x and 0.05-0.25 s on 0.6.0; a Stop after an edit with a 1 000-untracked-file
tree cost 30 s to 2.5 min on 0.5.x (6 093 native processes at 5-25 ms: one `git hash-object` per file, several times). That is consistent with "slow on every tool call and at
the end of every turn" on 0.5.x, and says 0.6.0 should already have removed most of it - unverified on Windows. With
the same assumption the prototype saves 9 native processes on every Stop with no change (45-225 ms) and 25 on every
Stop that runs the gate (125-625 ms), on top of the git work itself measured in section 2.

Static findings on Windows (code read, not run):

- **W4 (risk, unverified): the argument budget can exceed `CreateProcess`.** `script/command.go:63-77` sizes the
  `bash -c` argument from `getconf ARG_MAX`, default 131 072, capped at 100 000. Windows caps a whole command line at
  32 767 characters. Inside Git Bash `getconf` is on PATH (Cygwin, which MSYS2 derives from, reports 32 000; not checked
  here), so the budget lands well below the cap; started from PowerShell or cmd with only `Git\bin` on PATH there is no `getconf`, and a script with
  `{files}` over a large change set would fail to start ("The filename or extension is too long"). Fix: on
  `GOOS=windows`, cap the budget below 32 767 minus the rest of the command line.
- **`exec sh "$w"` in the hook command** (`.claude/settings.json`, written by the Baymax harness skill): MSYS has no
  real `exec`, so this is one more MSYS process per tool call. Sourcing the wrapper (`. "$w" hook pre-tool-use`) would
  save it, at the cost of running the wrapper inside the hook's shell (variables, `set` options). Worth it only if the
  calibration shows c_msys well above 20 ms.
- **The wrapper's `$(find ... -cnewer ...)`** (0.6.0, ctime stamp): a subshell fork plus `find`, two MSYS processes per
  call. A builtin `[ a -nt b ]` would cost none but compares mtime, which a user can set back with `touch`; the ctime
  check is the reason it is there. Keep it unless the calibration says otherwise.
- **Large repositories:** every capture is one `git status` with the prototype. `core.fsmonitor=true` (built in on
  Windows) and `core.untrackedCache=true` make that proportional to what changed instead of to the tree size. They are
  the user's git settings: the harness skill can recommend them for large Windows repositories, bmax must not set them.
- **JVM wrappers under Git Bash:** `./mvnw` and `./gradlew` are shell scripts; under MSYS each of their internal
  subshells is a fork. A gate that calls them many times pays that each time; one call per script (section 3) is also
  the Windows advice.

## 5. Plan

### Quick wins

| # | Change | Where | Gain (measured unless marked) | Trade-off |
| --- | --- | --- | --- | --- |
| Q1 | Stop hook hands its captured state to the gate (prototype a) | `gate/gate.go`, `hook/stop.go` | one capture fewer per Stop that runs the gate (part of the -38% below) | the reuse check waits for a running gate (up to 30 s) instead of answering beside it |
| Q2 | Maven single-module guidance in the harness: context-cache hygiene, JUnit parallel classes, `test` in the gate when there is no build cache extension, one `mvn` call for compile + lint | `stack-jvm.md` (Baymax) | slow gate 76.8 s to 16.8 s on the fixture; fast gate -21% | parallel tests must not share mutable state; changes are in the user's project |
| Q3 | Cap the `bash -c` argument below 32 767 characters on Windows | `script/command.go:63-77` | a script with many files no longer fails to start (risk, not reproduced) | smaller batches on Windows: more `bash` starts for very large change sets |
| Q4 | Recommend `core.fsmonitor` and `core.untrackedCache` for large repositories on Windows | harness skill guidance | `git status` proportional to the change set (estimated) | a background fsmonitor process; the user's git settings |

### Structural

| # | Change | Gain | Trade-off |
| --- | --- | --- | --- |
| S1 | One-status snapshot (prototype b) | capture -55%; Stop after an edit -38%, Stop with no change -53%, gate reused -38% (large repository); git processes 47 to 22 and 15 to 6; fixes B4 | the state key changes format (one run without reuse after the upgrade, as any upgrade already does); the snapshot code is new and carries the equivalence tests |
| S2 | Cheaper check after each external script (today one full `git status` each: 3 of the 5 statuses left, ~190 ms on the large repository) | up to ~190 ms per gate there, more on Windows | the check is what catches a script that writes to the tree; any shortcut (fsmonitor token, a declared read-only script) must keep that guarantee |
| S3 | Windows hook path: source the wrapper instead of `exec sh` | one MSYS process per tool call (estimated 15-60 ms) | changes `settings.json` hook commands (protected) and the plugin template; only if the calibration shows it matters |
| S4 | mvnd for the fast gate on Maven | fast gate -70-80% warm | 0.3 GB daemon between turns, stale state; a first-pass non-goal: the human decides |
| S5 | **Run `cli/bmax/scripts/windows-calibrate.sh` on a Windows machine**, 0.5.x, 0.6.0 and the prototype | turns section 4 into numbers | needs a Windows machine; owed since 0.6.0 |

### Order

1. Review the prototypes (a) and (b) on this branch and decide whether they ship as 0.6.1 (code ready, tests green; it
   needs the usual release: version, locks, wrappers - protected files, confirmed one by one).
2. Q2 (documentation, done on this branch: `stack-jvm.md`), then Q3 and Q4.
3. S5 before S2 and S3: on Windows the per-process cost decides whether they are worth their risk.

## 6. The Baymax plugin on Maven + Spring Boot (follow-up)

The plugin has no runtime code of its own: what a project pays per turn, commit and push is what the harness skill writes
(hook commands, git hooks, `bmax.yml`). A read-only pass over the skill for a single-module Maven + Spring Boot project
(bmax 0.6.0, measured in an ephemeral Maven container) found the configuration, not bmax, decided both correctness and
cost. Fixed on this branch:

| # | Finding | Kind | Fix |
| --- | --- | --- | --- |
| F1 | The javac errorformat pattern matches nothing in Maven output (`[ERROR] /abs/File.java:[12,34] msg`): a failed compile had 0 findings, every compile error had the same Stop fingerprint, so a second, different error was not relayed to the agent. The pattern also missed Windows paths. | bug | Maven pattern with a recorded fixture (`errorformat/maven-compiler-3.15.0`); drive letter in the javac pattern |
| F2 | `checkstyle:check` fails only on severity error; google_checks reports warnings: 30 violations, exit 0, PASS. | bug | `-Dcheckstyle.violationSeverity=warning`; pitfalls in `stack-jvm.md` |
| F5 | This branch's own "one `mvn` call for compile and Checkstyle" advice could pass a broken build (baseline, or a report from the previous run within the 2 s slack). | bug | allowed only as a correctness script parsed from the console, without `-q`, baseline or `reports:` |
| F7 | `-Dmaven.test.failure.ignore=true` in `.mvn/maven.config` turned failing tests into a PASS. | bug | `config: [.mvn/maven.config, .mvn/jvm.config]`: the guard reports a change there |
| F3 | The generated `AGENTS.md` ran the slow gate before the commit; the reuse key includes HEAD, so pre-push ran the suite again. | performance | commit, then `gate slow`, then push (template and this repository's `AGENTS.md`) |
| F6 | A turn that touched only docs still ran two Maven builds (7.3 s; 25 ms with `files:`). | performance | `files:` on compile and lint of `templates/bmax-maven.yml` |
| F4 | Every direct `./mvnw` call is denied (the command signature is `mvnw`), and running one test was undocumented. | DX | `bmax run test -- -Dtest=FooTest` and `bmax run -- ./mvnw <goals>` documented |
| F8 | `./mvnw` 3.3.4 forks about 105 more processes per call than `mvn` (counted on Linux; on Git Bash each is an MSYS fork, a projection). | Windows | note in `stack-jvm.md`; `./mvnw -v` / `mvn -v` rows in `windows-calibrate.sh` |
| F9 | `discover.sh` emitted no test runner for a Spring Boot pom and nothing about the Maven wrapper; Failsafe, `reuse: false` and the Spring context cache limit were undocumented. | DX/docs | discovery and `stack-jvm.md` |

**Skipping scripts by file type.** A global "only docs changed, skip the gates" rule was considered and rejected: guard and
secrets must see `.md` and `.yml` files (protected guides, leaked tokens), resources, migrations and configuration change
test results, and in some repositories the `.md` files are the product. The per-script `files:` glob, visible in `bmax.yml`
and guarded as a loosening (`files narrowed`), is the mechanism; `references/gates.md` now says what never to filter. Using
it on a compile exposed a bmax bug, fixed here: the changed-file lists dropped deleted paths, so deleting a class another
one still used skipped a `files:` compile and the gate passed. A deleted path now counts for a script that receives no files
(`pass_files: false`), with no extra git process.

Checked end to end on a Spring Boot 3.5.6 project with `templates/bmax-maven.yml` and the bmax of this branch: a compile
error fails with findings and a second, different one blocks the Stop again; a Checkstyle warning fails lint; a docs-only
edit skips compile and lint (497 ms); deleting a used class fails compile; a failing test fails the slow gate; the
failure-ignore flag is caught by the guard; a slow gate after the commit is reused by the next one (13 ms).

**Release dependency.** `templates/bmax-maven.yml` needs the deleted-file rule: it must not reach `main` pinned to bmax
0.6.0. The release follows the 0.6.0 path: tag `cli/bmax/v0.6.1` on this branch, pin it in both locks (protected files,
confirmed by the human), then merge.
Done: 0.6.1 is tagged on 98b0389 and pinned in both locks.

**Independent review of this part.** No blocker and no defect in the 0.6.1 deleted-file rule. One minor bmax finding is fixed
for the next release, with a failing test first: on the staged base, the original path of a rename made only in the work tree
(`git add -N`) counted as deleted, so a `files:` script could run when the commit had removed nothing. It erred on the safe
side. The template and reference findings are fixed in the plugin:
- the compile glob takes `lombok.config`, and the template and `gates.md` name the code-generator inputs to add;
- the lint glob takes `**/*.properties`, because Checkstyle checks resources by default;
- the Maven pattern is Java only, since kotlin-maven-plugin prints another shape;
- the stale-class note in `stack-jvm.md` is limited to `useIncrementalCompilation=false`;
- execution-level Checkstyle configuration is documented;
- the Windows `mvnw` note no longer points at a script that exists only in this repository.
