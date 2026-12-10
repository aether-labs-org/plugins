# bmax

Baymax's deterministic execution engine. One static binary per platform (Linux and macOS, amd64 and
arm64; Windows amd64 as `bmax.exe`, run through Git Bash), pinned per repository, no network and no model call at gate time. Every verdict comes from an
exit code, a parser or a baseline, never from a model.

## What it does

- Runs the scripts declared in `.agents/bmax.yml` (`bmax run <script>`) and groups them into gates (`bmax gate fast`),
  with timeout, retries, change scoping, a report parser per format (junit, sarif, checkstyle, eslint-json,
  errorformat), TSV baselines (a ratchet) and evidence of every run.
- Carries the builtins a project needs without any plugin: `guard`, `file-size`, `code-language`,
  `folder-layout`, `pattern`, `architecture-grep`, `test-presence`, `dependencies`, `memory`, `scope`,
  `merge-check`, `commit-message`, `branch-name`.
- Runs the agent hooks (`bmax hook pre-tool-use | stop`) and the git hooks (`bmax gate commit`, `bmax hook commit-msg`)
  for Claude Code, GitHub Copilot CLI and Devin CLI, through one hook file, `.claude/settings.json`.
- Reports drift of the harness itself (`bmax check`) and prepares a clone (`bmax setup`).

## Commands

| Command | What it does |
| --- | --- |
| `bmax run [--all] <script> [-- extra args]` | One declared script. Extra arguments are appended, each as one word. `--all` runs it over every tracked or untracked (not ignored) candidate file, as `bmax gate <name> --all` does, instead of the changed ones. |
| `bmax run [--timeout D] [--json] -- <command...>` | Any command: capture, verdict from the exit code, generic reduction. |
| `bmax gate <name> [--all] [--fresh] [--json]` | The gate's scripts, in order, under a lock. `--all` passes every tracked or untracked (not ignored) file instead of the changed ones. `--fresh` runs every script even where a stored PASS could be reused (see [Result reuse](#result-reuse)). |
| `bmax show <id> [--failures \| --full \| --json]` | A stored run or gate. |
| `bmax measure <script>` | Per-file counts as a TSV baseline on stdout. Never writes a file. |
| `bmax validate` | Strict validation of `bmax.yml`. Silent and exit 0 when valid; one line per issue and exit 3 otherwise. |
| `bmax check [--strict] [--measure]` | Warnings about the harness (`agents-size`, `hook-missing`, `githooks-inactive`, `baseline-stale`, ...). `--strict` exits 1 on any warning. |
| `bmax guard` | The `guard` script alone: did the harness get loosened since the base? |
| `bmax hook pre-tool-use [--setup] \| stop \| commit-msg <file>` | The hook entry points. The agent hooks always exit 0. |
| `bmax setup` | Per clone: activate the native git hooks (`core.hooksPath`), then run `bmax check`. |
| `bmax schema config \| result \| memory` | The JSON Schemas (the single contract source). |
| `bmax version` | `bmax <version>`. |

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | pass |
| 1 | fail (`bmax gate` also exits 1 when a `class: security` script was skipped) |
| 2 | skip (no changed file in scope, a missing tool, no base commit yet) |
| 3 | error: invalid config, pin mismatch, timeout, an unreadable report, no repository |
| 64 | bad usage |

## Distribution

The repository carries `.agents/bin/bmax` (a POSIX `sh` wrapper, `wrapper/bmax` here) and `.agents/bmax.lock`
(the version and the sha256 of each platform's binary). The wrapper downloads the pinned binary once into
`$XDG_CACHE_HOME/bmax/<version>/bmax` (macOS `~/Library/Caches/bmax/`), verifies it against the lock and
execs it. `BMAX_BINARY` (verified against the lock too) and `BMAX_RELEASE_URL` (a mirror) override the
source. In hook mode the wrapper never downloads: without a verified binary it answers `ask` (`deny`
under `bypassPermissions`/`dontAsk`) for PreToolUse and a non-blocking notice for Stop.

After a binary is verified the wrapper writes a stamp beside it (`bmax.verified`) and skips the sha256 while the
binary's ctime is older than the stamp (`find -cnewer`): about 6 ms per call instead of 30 on Linux. `cp -p` and
`touch -r` cannot set a ctime back, so a swapped binary is hashed again and refused. Busybox `find` has no
`-cnewer`: there every call hashes the binary (about 45 ms on Alpine); `apk add findutils` gives the fast path.

What the stamp does not stop: whoever can write the cache directory can rewrite the stamp and the binary together, so the
PreToolUse hook protects bmax's binary cache (`~/.cache/bmax`, `$XDG_CACHE_HOME/bmax`, `~/Library/Caches/bmax`,
`%LOCALAPPDATA%\bmax`) from the agent. On Windows the ChangeTime can be set through the native API, which `touch` and `cp -p`
cannot; and on a filesystem with coarse timestamps a swap in the same tick as the stamp is not seen.

### Which repository a command works on

The wrapper of a repository (`.agents/bin/bmax`) exports `BMAX_ROOT=<that repository>`, overriding any inherited value; the plugin's
copy (`bmax/bin/bmax`) unsets it. `bmax` takes the root of a command from `BMAX_ROOT` when it is set (it must be the top-level of a git
work tree, else `bmax` exits 3), and otherwise from the git top-level of the working directory. An agent session can leave its
repository (`cd` into a nested repository or a worktree, which is another git repository); `BMAX_ROOT` keeps the commands, `bmax
hook stop` and the protected set on the project. `bmax hook pre-tool-use` checks each write target against the protected set of the
repository that contains the target (a repository without `.agents/bmax.yml` has none, except in `--setup` mode, which applies
the setup defaults), and intercepts declared scripts with the config of the repository the command runs in.
`BMAX_ROOT` is only the hand-off from the wrapper to the `bmax` process it execs: `bmax` removes it from the environment of every script and
command it runs, so a `bmax` binary started inside a script works on its own working directory. For the same reason `bmax` removes the repository-local git variables (`git rev-parse --local-env-vars`: `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, ...) that a git hook exports: a script that runs `git init`, `git config` or `git commit` in another directory must not act on the repository being committed or pushed. `bmax`'s own git calls keep the inherited environment, and the script still runs in the repository root. A script that needs the index of the commit (a scanner of the staged content) reads it from `BMAX_GIT_INDEX_FILE`, the absolute path of the index bmax's git calls use: the hook's `GIT_INDEX_FILE` made absolute (`git commit -a` and `git commit <paths>` hand over a temporary `index.lock`), else the default index of the work tree.

```
make -C cli/bmax dist VERSION=0.6.0     # dist/bmax-<os>-<arch> and dist/SHA256SUMS, byte-identical on a rebuild
make -C cli/bmax lock VERSION=0.6.0     # prints a bmax.lock from dist/SHA256SUMS
```

Releases are tags `cli/bmax/vX.Y.Z` (pre-releases `-rc.N`) pushed by the owner;
`.github/workflows/release-bmax.yml` tests, builds, attests and publishes them.

## Result reuse

A gate does not run a script again on the exact same state. A script's **key** is the sha256 of the bmax version, the OS and
architecture, HEAD, a digest of the index (`git ls-files -s -v`), the work tree (every record of one `git status --porcelain=v2`
with its full object names, plus the content hash of every path whose work-tree copy git does not name: unstaged and untracked
files, conflicted paths, and every file flagged skip-worktree or assume-unchanged; a symlink counts by its target text), the
base commit of the gate's `changes` (a ref in `BMAX_GUARD_BASE` counts as the commit it
resolves to), the resolved script configuration, the files the script
receives, and the path, size and mtime of every `requires:` binary as `PATH` resolves it. A PASS is recorded in
`.agents/run/reuse.json` (and the key in the run's `meta.json`); any gate, from the Stop hook, the git hooks or `bmax gate`,
that finds an entry for the key younger than 24 hours, whose run still exists and says pass, prints `PASS (reused from run
<id>, <age> ago)` instead of running the script (`reused_from` in `--json`). Staging, committing or editing anything changes
the key.

- Never reused: a script with `reuse: false` (for inputs git does not see: integration tests, an SCA scanner with its own
  advisory database; turning it back on is a guard loosening), a PASS after a retry, a failure, `merge-check`, `branch-name`,
  anything in a repository with `.gitmodules`, anything in a gate run with `bmax gate <name> --fresh` or `BMAX_FRESH=1`
  (for example `BMAX_FRESH=1 git push`). `bmax run <script>` always executes and stores nothing: only gates store a PASS.
- A failure, an error or a PASS that needed a retry on the state a PASS was stored for forgets that PASS (after a gate, also
  under `--fresh`, and after `bmax run <script>`): the next gate runs the script again.
- A gate whose hook hands over another index than `.git/index` (`git commit -a` and `git commit <paths>` stage into a temporary
  `index.lock`) looks nothing up and stores nothing. Scripts receive the index bmax's git calls use as `BMAX_GIT_INDEX_FILE`
  (absolute) and never `GIT_INDEX_FILE`: `secrets-staged` runs `GIT_INDEX_FILE="$BMAX_GIT_INDEX_FILE" gitleaks git --staged ...`.
- Not in the key: variables that change what a run selects or how it behaves (`PYTEST_ADDOPTS`, `MAVEN_ARGS`, `GRADLE_OPTS`,
  `JAVA_TOOL_OPTIONS`, ...) and `JAVA_HOME`. Run the gate with `--fresh` when they are set.
- Nothing is stored by a gate that changed the work tree, was interrupted, or had a script that errored. The gate then names up
  to ten of the changed paths: `warning: the gate changed the tree: <paths> - add build outputs to .gitignore, or make the
  script not write`.
- The Stop hook skips when every script of the `fast` gate would be reused, so a gate the agent ran just before stopping is
  not run a second time. It answers that under the gate lock and, when the gate must run, runs it on the same state before
  releasing the lock: a Stop that comes while another gate runs waits for it (up to 30 s). A `pre-push` after `bmax gate slow` also reuses each script that can be reused; the gate itself
  still runs (a gate run is created, and `merge-check` and `branch-name`, which are never reused, execute again).
- Evidence pruning keeps the run behind the newest stored PASS of each script and gate. `.agents/run/reuse.json` is among the
  protected files: a forged entry would also need a run directory with a matching `meta.json`.

`BMAX_TRACE=<file>` appends one line per phase (`pid`, phase, milliseconds, detail) to the file: a diagnostic of where a gate
spends its time. `scripts/windows-calibrate.sh` (run it from a repository with a harness, in Git Bash on Windows) measures
the cost of a process, of the wrapper, of the PreToolUse hook and of the fast gate on the machine, before and after a release.

## Evidence

Each run is stored in `.agents/run/runs/<id>/` (`<id>` is `YYYYMMDD-HHMMSS-<4 hex>`): `meta.json` (the
result, the same document as `--json`), `output.log` and copies of the declared reports; a gate adds a
`gate.json`. The log is written in chunks of about 64 KB, or when 250 ms passed since the last write, so a killed bmax loses little of it. At most 50 runs and 200 MB are kept. The directory is local: never commit it. Redaction is best
effort: secret-looking environment values, AWS keys, GitHub tokens, JWTs and private-key blocks become
`‹redacted›` in the log, in `meta.json` and on stdout.

## Recorded fixtures

`testdata/formats/` holds real output of the tools whose format bmax parses, with the exact command and the
tool version that produced it (`README.md` there lists them). `testdata/hooks/` holds hook payloads built
from the documented shapes.

## Build and test

```
make -C cli/bmax build    # dist/bmax
make -C cli/bmax test     # gofmt, go vet, go test
bash tests/bmax_test.sh   # end to end, through the built binary
bash tests/bmax_wrapper_test.sh   # wrapper, dist, bmax setup
```

Design: `docs/specs/2026-11-04-baymax-harness-v0.5-design.md`.
