# 0006. Secrets scanned in gitleaks git modes

Status: accepted
Date: 2026-12-10

## Context and problem statement

This repository's `secrets` script runs `gitleaks detect --no-git` in the fast and the commit gate. That mode reads the
whole directory, git-ignored files included: local agent worktrees under `.claude/worktrees/` (hence the allow-list in
`.gitleaks.toml`), build output under `cli/bmax/dist/`, a local `.env`. Those files never enter history, but they cost
time and can raise findings that block a commit. The Baymax templates moved to the git modes in bmax 0.6.0 (ADR 0005's
release); this repository should run what it ships.

## Considered options

### gitleaks git modes, one script per gate (recommended)

- Fast gate: `gitleaks git --pre-commit`, the unstaged changes to tracked files.
- Commit gate: a new `secrets-staged`, `gitleaks git --staged` on the index the commit is built from
  (`GIT_INDEX_FILE="$BMAX_GIT_INDEX_FILE"`, so `git commit -a` and `git commit <paths>` are scanned too).
- Good: reads exactly what git tracks or stages; ignored files are never read; a staged token is refused at commit.
- Bad: a secret in a new, untracked file is not scanned until it is staged (then the commit gate refuses it).

### Keep `gitleaks detect --no-git`

- Good: also sees untracked and ignored files.
- Bad: slower as ignored folders grow; findings in files that can never be committed; this repository would not run
  what its templates generate.

## Decision outcome

Chosen: the git modes. Confirmed by Igor on 2026-12-10. Loosened, by id or file:

- `.agents/bmax.yml#secrets`: removed from the commit gate, where `secrets-staged` replaces it; its command reads the
  unstaged changes to tracked files instead of the whole directory.

`.gitleaks.toml` is unchanged: its allow-list of `.claude/worktrees/` is no longer needed by these modes, and removing it
is left for a later change.

## Consequences

- Needs bmax 0.6.0 or later, which sets `BMAX_GIT_INDEX_FILE` for scripts; with an older engine the commit gate fails
  closed (every commit refused).
- A secret in a new file is caught when it is staged, at the commit gate, not by the fast gate.

## Evidence

- Design part F: `docs/specs/2026-12-09-bmax-perf-design.md`.
- Templates: `plugins/baymax/skills/harness/templates/bmax-*.yml`; the `git commit -am` and `git add` + `git commit`
  cases in `tests/baymax_templates_test.sh` (a partial commit, `git commit <file>`, was checked by hand on 2026-12-10).
