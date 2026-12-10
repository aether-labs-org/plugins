# AGENTS.md - aether-labs plugins

Monorepo of Claude Code plugins: `plugins/baymax`, `plugins/second-brain` and `plugins/solutions-architect`. Bash test suite
in `tests/`, Python helpers.

## Setup

Once per clone: `sh .agents/bin/bmax setup` (fetches the pinned `bmax`, activates the git hooks, reports drift).

## Commands

| Purpose | Command |
| --- | --- |
| A declared script | `sh .agents/bin/bmax run <script>` (the scripts are in `.agents/bmax.yml`) |
| Fast gate, before you stop | `sh .agents/bin/bmax gate fast` |
| Slow gate, before a push | `sh .agents/bin/bmax gate slow` |
| An undeclared command, with evidence | `sh .agents/bin/bmax run -- <command>` |
| Whole test suite (about 220s, exit code only) | `make check` |
| Validate the three plugin manifests (needs the `claude` CLI) | `make validate` |

Do not pipe the output of `bmax`: it is already reduced. The rest of any run: `sh .agents/bin/bmax show <id> [--failures | --full]`.
A declared tool called directly (for example `make check` when `suite` is a script) is denied with the `bmax run` to use.
Do not run `make check` after every edit: it belongs to the slow gate.

## Working

- A task with several steps gets a plan in `.agents/plans/<slug>.md`: `# <title>`, `Status: active`,
  `Scope: <globs>`, and a `## Acceptance` checklist. Change files outside its `Scope` only after updating it.
- Fix the cause of a failing check. Never edit a test expectation, a baseline or a threshold to make a gate pass.
- Notes for yourself between sessions go in `.agents/run/handoff.md` (local, never committed).
- Commits are conventional (`feat|fix|docs|refactor|test|chore|perf|build|ci|style|revert`, optional scope); branches are
  `feat/*`, `docs/*` or `claude/*`, merged through pull requests.
- A plugin never references another plugin (`docs/architecture.md`); each one must work installed on its own.

## Boundaries

- Protected files (`.agents/bmax.yml`, `.agents/bmax.lock`, `.agents/bin/`, `.agents/baselines/`, `.agents/githooks/`, agent
  settings, the guides listed in `bmax.yml`, `docs/review.md`, ADRs) are changed only when the human confirms the edit:
  explain the change you want and why, and let them confirm or make it. Do not edit them through the shell.
- Never use `git commit --no-verify`, change `core.hooksPath`, or set `BMAX_BINARY` or `BMAX_RELEASE_URL` yourself.
- This protection is friction with evidence, not a security boundary.

## Before you finish

1. Run `sh .agents/bin/bmax gate fast`; read every failure and fix it. Before a push, commit first, then run
   `sh .agents/bin/bmax gate slow`, then push: the pre-push hook reuses that run (the reuse key includes HEAD).
2. Ask the human whether to run the independent review (`docs/review.md`).
3. Close the plan: delete `.agents/plans/<slug>.md` and add one line to `.agents/progress.md`:
   `- YYYY-MM-DD <slug>: done|partial|abandoned — <one line>`.
4. Propose lessons worth keeping to the human; the triaged ones go in `.agents/lessons.md`.

## Pointers

- Plugin isolation rule -> `docs/architecture.md`
- Review checklist -> `docs/review.md`
- Decisions -> `docs/adr/`
- Plans and specs -> `docs/plans/`, `docs/specs/`
