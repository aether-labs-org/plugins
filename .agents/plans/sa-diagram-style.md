# solutions-architect - AWS diagram style standard

Status: active
Scope: plugins/solutions-architect/**, tests/sa_*.sh, tests/python/test_aws4_library.py, tests/fixtures/sa/**, docs/specs/2026-12-03-sa-diagram-style-design.md, docs/plans/2026-12-03-solutions-architect-diagram-style.md, docs/adr/0004-diagram-single-file-conditional-pages.md (human-confirmed), docs/plans/2026-09-22-solutions-architect-plan.md (D8 note), .agents/plans/sa-v0.3-discovery.md and .agents/progress.md (closed at the human's request), .agents/plans/sa-diagram-style.md

Spec: `docs/specs/2026-12-03-sa-diagram-style-design.md`. Plan: `docs/plans/2026-12-03-solutions-architect-diagram-style.md`.
Open before starting: `.agents/plans/sa-v0.3-discovery.md` is still `active` on the same scope - confirm with the human whether it is done.

## Acceptance

- [ ] `tests/fixtures/sa/diagram/architecture.drawio` (overview + network + dr) passes with 0 errors and 0 style warnings.
- [ ] Duplicate id, missing target/parent, link to a missing page and a missing required page fail; `--pages overview` validates only the overview.
- [ ] Wrong category colour, deprecated name, global service inside a Region and a connector without `jumpStyle` are warnings with line 1 `pass`.
- [ ] A manifest with no `network` component passes without a Rede page and without a VPC.
- [ ] Every existing test in `tests/sa_diagram_test.sh` and `tests/sa_structure_test.sh` passes unchanged.
- [ ] Every `mxgraph.aws4.*` named in the skills is a current library name; `bedrock`, `group_vpc2`, `cloudwatch_2` are in the allowlist.
- [ ] A generation from `evals/_fixtures/workspace` following the new skill gives 0 errors and 0 warnings, and the exported PNG was checked by eye.
- [ ] ADR-0004 confirmed by the human.
- [ ] Gates `fast` and `slow` green; `make validate` green.
- [ ] Paid evals run only with the human's approval of the cost.
