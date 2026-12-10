# 0005. bmax result reuse

Status: accepted
Date: 2026-12-10

## Context and problem statement

Every gate ran every script, even on a state it had just checked: the Stop hook re-ran the fast gate the agent had run a
moment before, and `git push` re-ran the slow gate `bmax gate slow` had passed. On JVM projects a gate with no change
cost 16-24 s, and up to 20 minutes on real repositories. Letting a gate pass without executing changes what a green gate
means, so the rules are recorded here.

## Considered options

### Reuse a PASS keyed by the state, for 24 hours (recommended)

- Good: a gate on a state already checked costs about 40 ms (Gradle 16.6 s, Maven 24.1 s with no change); the Stop hook
  and pre-push stop repeating the agent's own gates.
- Bad: inputs outside the key (git-ignored files, tools not in `requires:`, environment variables, the network, the
  clock) can change a verdict while the key stays the same.

### No reuse: rely on the build tools' caches only

- Good: every gate executes.
- Bad: the JVM still starts and the build tool still plans (0.8-2.5 s per gate on the fixtures); linters, scanners and
  test runners without a cache gain nothing; the Stop hook still repeats the agent's gate.

### Reuse without a time limit

- Good: more hits.
- Bad: a week-old PASS could stand at push time against drift outside git (dates in tests, a republished `SNAPSHOT` or
  `:latest`, a new advisory).

## Decision outcome

Chosen: reuse keyed by the state, 24 hours, on by default from bmax 0.6.0. Confirmed by Igor on 2026-12-09 (design) and
2026-12-10 (fixes from the independent review).

- **Key** (sha256): bmax version, OS and architecture; HEAD, the index and the work tree (diff without external drivers or
  textconv, untracked files, skip-worktree and assume-unchanged files); the gate's base commit (`BMAX_GUARD_BASE`
  resolved to a commit); the script id and its resolved configuration; the files it receives; the path, size and mtime
  of every `requires:` binary.
- **Never reused**: a failure; a PASS after a retry; scripts with `reuse: false`; `merge-check`, `branch-name`,
  `commit-message`; repositories with `.gitmodules`; a gate run on an index other than the default one (`git commit -a`,
  `git commit <paths>`); a gate run with `--fresh` or `BMAX_FRESH=1`.
- **Only gates store**: `bmax run <script>` always executes and never stores.
- **A failure forgets**: a failure, or a PASS that needed a retry, deletes the stored PASS of the same key.
- **Protected**: `.agents/run/reuse.json`; turning `reuse` back on for a script that had `reuse: false` is a guard
  loosening.

Loosened, by id or file: none in this repository (no script has `reuse: false`). The engine: `cli/bmax/internal/reuse`,
`cli/bmax/internal/gate`, `cli/bmax/internal/script`, `cli/bmax/internal/hook/stop.go`.

## Consequences

- A green gate may name earlier evidence: `PASS (reused from run <id>, <age> ago)`, `reused_from` in JSON.
- When a run depends on something outside the key (variables such as `PYTEST_ADDOPTS` or `MAVEN_ARGS`, a switched
  `JAVA_HOME`, external services), run the gate with `--fresh`, or mark the script `reuse: false` (integration and e2e
  tests, SCA scanners with their own database).
- Minor version: bmax 0.6.0. Configurations that use `reuse:` need 0.6.0; 0.5.x rejects the key.

## Evidence

- Design part B and its containment table: `docs/specs/2026-12-09-bmax-perf-design.md`.
- Tests: `cli/bmax/internal/reuse`, `cli/bmax/internal/gate/reuse_test.go`, `cli/bmax/internal/hook/reuse_test.go`,
  `cli/bmax/internal/cli/reuse_test.go`.
- Measured in ephemeral containers: Stop after the agent's gate 0 scripts, 23 ms; pre-push after `gate slow` 2.05 s →
  33 ms; Gradle fixture 16.6 s → 39 ms; Maven fixture 24.1 s → 42 ms.
