# <Solution name> - Solution Architecture

| | |
|---|---|
| Status | <stage and gate summary from the manifest> |
| Region(s) | |
| Last updated | YYYY-MM-DD |

## 1. Goals and requirements
Links: [framing](framing.md) (goals, non-goals, anti-goals; omit when there is none) and
[requirements](requirements.md). Top quality goals (NFR ids and measures):

## 2. Constraints
CON ids and what each rules out.

## 3. Context
![Context](diagrams/context.mmd) - who uses the system and what it depends on.

## 4. Solution strategy
Three to five sentences: the direction ADR (`decisions/0001-direction.md`, when it exists) first (the candidate chosen and why the others lost),
then the key decisions and why, each with its ADR link.

## 5. Building blocks
![Overview](diagrams/architecture.overview.svg) - one line per component (manifest id, service, ADR).

## 6. Runtime view
![Data flow and security](diagrams/architecture.overview.svg) - the numbered flows (Flow layer) and trust boundaries (Security layer).

## 7. Deployment and network
![Network](diagrams/architecture.network.svg) - accounts, VPC, subnets, egress; IaC in `<iac_path>/`. Omit when the design has no network page.

## 8. Cross-cutting concepts
Security and LGPD, observability, resilience and DR (![DR](diagrams/architecture.dr.svg), when the design has a DR page), tagging.

## 9. Decisions
| ADR | Title | Status |
|---|---|---|

## 10. Quality and cost
Link: [estimate](finops/estimate.md). Monthly list price, cost per business unit, IaC gate result.

## 11. Risks and technical debt
Link: [risks](risks.md).

## 12. Glossary

<!-- A workspace with the four per-view files uses `diagrams/<view>.drawio.svg` instead (topology, dataflow-security, network, dr). -->
