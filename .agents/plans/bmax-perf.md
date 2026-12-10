# bmax performance and DX

Status: active
Scope: cli/bmax/**, tests/bmax_wrapper_test.sh, tests/bmax_test.sh, tests/bmax_gitenv_test.sh, tests/baymax_templates_test.sh, tests/baymax_scripts_test.sh, tests/baymax_skill_test.sh, tests/baymax_catalog_test.sh, plugins/baymax/skills/harness/templates/**, plugins/baymax/skills/harness/references/**, plugins/baymax/skills/harness/scripts/discover.sh, docs/specs/2026-12-09-bmax-perf-design.md, docs/plans/2026-12-09-bmax-perf.md, .agents/plans/bmax-perf.md, .agents/progress.md, .agents/bin/bmax, plugins/baymax/bmax/bin/bmax, .agents/bmax.lock, plugins/baymax/bmax/bmax.lock, .agents/bmax.yml, docs/adr/0005-*.md, docs/adr/0006-*.md, plugins/baymax/.claude-plugin/plugin.json, tests/structure_test.sh, .agents/plans/bmax-windows-wrapper.md

Design: docs/specs/2026-12-09-bmax-perf-design.md. Implementation plan: docs/plans/2026-12-09-bmax-perf.md. Protected files
(wrapper copies, locks, bmax.yml, ADRs) change only at the release, with the human's confirmation.

## Acceptance

- [x] Tasks 1-8 of the implementation plan done, with their tests
- [x] gofmt, go vet (linux, windows, darwin), go test ./..., bmax/wrapper/gitenv and Baymax shell tests green (except the release-only check: plugin wrapper copy byte-identical)
- [x] Fast gate green
- [x] Benchmarks in ephemeral containers meet the spec's acceptance numbers (wrapper, gate spawns, untracked files, logs, reuse, JVM fixture) - 2026-12-10
- [x] Secrets git modes verified with gitleaks; Maven extension enabled by property verified
- [x] Docker images, volumes and containers created for the benchmarks removed
- [x] Independent review findings fixed (plan task 10)
- [ ] Windows calibration before and after on the human's machine, or marked "not verified"
- [x] Release 0.6.0-rc.1 (human's OK 2026-12-10), both locks with windows-amd64, plugin 0.6.0-rc.1, ADR 0005 (reuse), ADR 0006 + this repository's bmax.yml secrets in git modes, gates green on the rc
- [ ] Release 0.6.0 after the Windows calibration, locks and plugin 0.6.0, PR ready
