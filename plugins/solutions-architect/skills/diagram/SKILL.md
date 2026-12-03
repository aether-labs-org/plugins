---
name: diagram
description: >
  Draws a draw.io architecture file for a solutions-architect workspace - overview (topology, data
  flow), network (VPC, AZ, subnets) and DR pages - in the house style, with AWS4, Kubernetes and
  third-party icons (Kafka, Datadog...), validates it against manifest.json and exports PNG/SVG per
  page. Use for diagrams tied to architecture/manifest.json; else the drawio skill.
allowed-tools: Bash(python3 ${CLAUDE_PLUGIN_ROOT}/scripts/validate_drawio.py *), Bash(python3 ${CLAUDE_PLUGIN_ROOT}/scripts/embed_icons.py *), Bash(bash ${CLAUDE_PLUGIN_ROOT}/scripts/export_drawio.sh *)
---

# Diagram

One native `.drawio` file, `architecture/diagrams/architecture.drawio`, written as **uncompressed
XML**, with the pages the design needs: `overview` always, `network` and `dr` when a manifest
component lists them, `detail-<id>` for a container that would clutter the overview. A script
validates it before anyone sees it. The diagram shows accepted decisions only: every component on it
(AWS service, Kubernetes workload or third-party product) carries the `component_id` of a manifest
component. The look of every page is `references/style.md`; do not restate or vary it.

## Procedure

1. Read `manifest.json`, the accepted ADRs, `references/views.md` (what each page must show),
   `references/style.md` (the look) and `references/aws/aws4-shapes.md` (the XML patterns to copy).
   When a component runs on Kubernetes, also read `references/kubernetes-shapes.md`; when it is a
   product without an AWS icon (Kafka, Datadog, Prometheus, Argo CD, Vault...), read
   `references/third-party-icons.md`.
2. Detect the format. If diagrams/architecture.drawio exists it is the diagram; otherwise the per-view files (topology.drawio, network.drawio, dataflow-security.drawio, dr.drawio) are.
   A workspace with only the per-view files keeps its format: edit those four files, validate each
   with `--view <view>`, and offer the migration once. Accepted, the migration writes
   `architecture.drawio`, validates it, updates the links in the `docs` output, and deletes the old
   files and their exports only after an explicit confirmation. If you cannot ask (no question tool,
   or the request says not to ask), do not migrate.
3. Work out the required pages from `diagrams` in the manifest: `overview`; `network` if a component
   lists `network`; `dr` if one lists `dr`. If the request covers fewer pages, say which pages the
   manifest requires, ask which to draw and follow the answer. If you cannot ask, the request is the
   decision. Say at the end which pages still miss for the architecture gate.
4. Check the manifest fields the footer and tooltips need: `system`, `owner`, `repo`, `version` at the
   top, and `owner`, `sla`, `runbook` per component. Ask for what is missing in one round with the
   question tool (up to 4 questions per round; for an SLA, suggest the `measure` of the NFRs that
   the component's ADR addresses). Write the answers into the manifest; "don't know" leaves the field
   out. If you cannot ask, write "a confirmar" (pt-BR) or "to be confirmed" (en) and do not stop.
5. Write the required pages into `architecture/diagrams/architecture.drawio`. Pages you were not asked
   for that already exist stay as they are, except the overview link to a page you add.
   - Every component is an `<object label="..." component_id="<manifest id>">` wrapping its `mxCell`.
   - Every container is an `<object ... sa_kind="account|region|vpc|az|subnet-public|subnet-private|k8s-cluster|k8s-namespace">`;
     VPCs and subnets also carry `cidr="..."`; DR regions carry `role="primary|secondary"`.
   - Nest by `parent`: subnet inside AZ inside VPC inside Region inside AWS Cloud; namespace inside
     cluster. Positions can be approximate; flow reads left to right.
   - A trust boundary is an overlay, not a container: `sa_kind="trust-boundary"` on `layer-security`.
   - Page ids, layer ids, tags, legend, footer, tooltips and links are in `references/style.md`.
   - A third-party icon is an `<object ... sa_icon="<slug>">` with `shape=image` and no image data;
     the next step embeds it.
6. Embed the third-party icons (skip when the file has no `sa_icon`):

   ```bash
   python3 ${CLAUDE_PLUGIN_ROOT}/scripts/embed_icons.py architecture/diagrams/architecture.drawio \
     --catalog ${CLAUDE_PLUGIN_ROOT}/providers/icons/catalog.json
   ```

7. Validate:

   ```bash
   python3 ${CLAUDE_PLUGIN_ROOT}/scripts/validate_drawio.py architecture/diagrams/architecture.drawio \
     --allowlist ${CLAUDE_PLUGIN_ROOT}/providers/aws/aws4-allowlist.txt \
     --allowlist ${CLAUDE_PLUGIN_ROOT}/providers/kubernetes/kubernetes-allowlist.txt \
     --icons ${CLAUDE_PLUGIN_ROOT}/providers/icons/catalog.json \
     --library ${CLAUDE_PLUGIN_ROOT}/providers/aws/aws4-library.tsv --manifest architecture/manifest.json
   ```

   Add `--pages overview,network` (the pages you wrote) for a partial request. Fix every problem it
   lists and run it again until line 1 reads `pass`. Fix each `warn:` line too, or justify the ones you
   keep in the final message. Never edit an allowlist, the library or the icon catalog to make a shape
   pass - pick an existing shape. After editing a page with `sa_icon` cells, run step 6 again.
8. Write the C4 context and container views as Mermaid in `architecture/diagrams/context.mmd` and
   `container.mmd` (`references/c4-mermaid.md`); they render in pull requests.
9. Export for people who do not use draw.io (one file per page, beside the `.drawio`):

   ```bash
   bash ${CLAUDE_PLUGIN_ROOT}/scripts/export_drawio.sh architecture/diagrams/architecture.drawio svg
   ```

   `skip` means draw.io Desktop is not installed: say so and deliver the `.drawio` file. If the
   `drawio` skill from the jgraph plugin is available, you may use it for ELK layout of the XML; the
   validator still has the last word.
10. Add the view names to each component's `diagrams` list in the manifest.
11. In the final message, list the "a confirmar" fields and the pages that still miss for the gate.

## Exit gate

`validate_drawio.py` passes in multi-page mode with `--manifest` (every required page present). A
workspace that still has the per-view files passes `--view` with `--manifest` for each of its view
files (`dr.drawio` may be absent when the requirements record no DR); that mode prints no style
warnings.
