# 0004. Diagrams: one file with conditional pages

Status: accepted
Date: 2026-12-03

## Context and problem statement

D8 (`docs/plans/2026-09-22-solutions-architect-plan.md`, 2026-09-22) made four views mandatory, one `.drawio` file
each: topology, network, data flow + security, DR (DR skippable when the requirements record no DR). It was recorded
without a rationale. A 2026-12-03 audit against the diagram style checklist found:

- The validator fails the `network` view without a VPC container (`scripts/validate_drawio.py:120`), so a design
  with no VPC (API Gateway + Lambda + DynamoDB) cannot pass the stage-3 gate without drawing a VPC that does not exist.
- The same component is drawn in three or four files; an ADR that changes it means editing each one, and they drift.
- The checklist asks for layers (Architecture, Flow, Security, Legend) and drill-down between pages
  (`data:page/id`). Flow and Security layers on a topology already are the data-flow/security view, and page links
  do not work across files.
- Architecture documentation practice (ISO/IEC/IEEE 42010, C4, arc42) picks views by the concerns they answer; none
  prescribes a fixed set.

The four concerns of D8 are right for this plugin; the fixed, one-file-per-view form is the problem.

## Considered options

### One file, conditional pages (chosen)

`architecture/diagrams/architecture.drawio`: an `overview` page always (topology plus flow and security as layers),
a `network` page when a component lists `network` in the manifest, a `dr` page when one lists `dr`, optional
`detail-*` pages, and drill-down links between them.

- Good: no duplication; fits the layer and drill-down checklist; no invented VPC.
- Bad: validator, stage-3 gate, review, docs export and eval graders change.

### Four files, conditional

- Good: smallest change; fixes the VPC defect.
- Bad: flow and security layers repeat the data-flow view; no drill-down between views.

### Keep D8

- Good: nothing changes.
- Bad: the VPC defect and the duplication stay.

## Decision outcome

Chosen: one file with conditional pages; supersedes D8. Confirmed by Igor on 2026-12-03.

- The manifest vocabulary (`topology`, `network`, `dataflow-security`, `dr`) does not change; the `design` skill keeps
  deciding which views each component appears in, and so which pages exist.
- A v0.3 workspace with the four files stays valid: `validate_drawio.py --view` keeps today's rules plus the
  structural errors (duplicate ids, a parent, source or target that does not exist), and every
  consumer uses one rule - if `diagrams/architecture.drawio` exists it is the diagram; otherwise the per-view files are.
  The `diagram` skill offers the migration once and deletes old files only on explicit confirmation.
- When a request covers fewer pages than the manifest requires, the skill suggests the required pages, asks, and
  follows the answer; the `architect` gate still requires every required page.

## Consequences

- `validate_drawio.py` gains a multi-page mode (structural errors fail; style rules warn) and prints one line per
  manifest view, so the regex graders of the evals do not change; only the file graders point at `architecture.drawio`.
- `export_drawio.sh` exports one image per page (`architecture.<page>.svg`); the SAD template links them.
- `review` checks 4 and 6 read the `dr` and `network` pages (or the legacy files).

## Evidence

- Spec: `docs/specs/2026-12-03-sa-diagram-style-design.md` (facts F6, F9; section 4).
- Plan: `docs/plans/2026-12-03-solutions-architect-diagram-style.md`, `.agents/plans/sa-diagram-style.md`.
