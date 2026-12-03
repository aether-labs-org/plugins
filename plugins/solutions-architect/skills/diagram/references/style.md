# Diagram style - the single source

How every page of `architecture/diagrams/architecture.drawio` looks. The shape patterns per
provider are in `aws/aws4-shapes.md`, `kubernetes-shapes.md` and `third-party-icons.md`; what each
page must show is in `views.md`. This file is the only place the style rules are written: copy the
fragments below instead of paraphrasing them. `validate_drawio.py` warns (it never fails the gate)
on the deviations that have a Warning line below, with the message quoted there; the other rules
are not checked, so follow them by hand.

All values come from the draw.io 32.7.4 shape palettes, except the group label colour.

## Text

- Every vertex: `fontFamily=Helvetica;fontSize=12;fontColor=#232F3E`.
- Every connector: `fontFamily=Helvetica;fontSize=11;fontColor=#232F3E;labelBackgroundColor=#FFFFFF`.

Warning: `text must be fontFamily=Helvetica;fontSize=12;fontColor=#232F3E`.

## Group labels

Group border, fill and icon stay the official ones (`aws4-shapes.md`). The label colour does not:
use `fontColor=#232F3E` on AWS Cloud, Region, VPC, AZ and subnets. The official label colours do not
reach 4.5:1 (WCAG AA) on the page background - VPC `#AAB7B8` is 2.06:1, Region and AZ `#147EBA`
4.45:1, public subnet `#248814` 4.15:1, private subnet `#147EBA` 4.00:1; `#232F3E` is 12:1 or more.

Warning: `group label must be fontColor=#232F3E`.

## Service and resource icons

The label sits below the icon: `verticalLabelPosition=bottom;verticalAlign=top;align=center;aspect=fixed`.
The fill is the category colour, unchanged; read the colour of a given name in column 2 of
`providers/aws/aws4-library.tsv`. Never invent a name: it must be in that file (old names and the
icons of retired services are in the allowlist but warn).

| Kind | Style | Stroke |
|---|---|---|
| Service icon | `shape=mxgraph.aws4.resourceIcon;resIcon=mxgraph.aws4.<name>;fillColor=<category>` | `strokeColor=#ffffff` (white glyph) |
| Resource icon | `shape=mxgraph.aws4.<name>;fillColor=<category>` | `strokeColor=none` |

| Category | Colour |
|---|---|
| Compute, Containers | `#ED7100` |
| Storage | `#7AA116` |
| Database, Developer Tools | `#C925D1` |
| Networking and Content Delivery, Analytics | `#8C4FFF` |
| Application Integration, Management and Governance | `#E7157B` |
| Security, Identity and Compliance | `#DD344C` |
| Artificial Intelligence and Machine Learning | `#01A88D` |
| General resources (Users, Client...) | `#232F3D` |

Warnings: `{shape} fill {got} is not its category colour {want}`, `service icon needs strokeColor=#ffffff`,
`label must sit below the icon`, `{shape} is deprecated, use {hint}`, `{shape} is not in the current
library` (an old or retired name with no current one).

## Connectors

`edgeStyle=orthogonalEdgeStyle;jumpStyle=gap;html=1;endArrow=block;endFill=1`, leaving on the right
and entering on the left (`exitX=1;exitY=0.5;entryX=0;entryY=0.5`) when the layout allows. Flow reads
from left to right. Connectors sit on the `layer-flow` layer and a label starts with the step number.
A connector with a tag is an `<object>` wrapper (the tag is an attribute of the wrapper).

The main path: tag `main-path` and `flowAnimation=1`.

```xml
<object id="e2" label="2 HTTPS (TLS 1.2+)" tags="main-path">
  <mxCell style="edgeStyle=orthogonalEdgeStyle;jumpStyle=gap;html=1;endArrow=block;endFill=1;rounded=0;exitX=1;exitY=0.5;entryX=0;entryY=0.5;flowAnimation=1;fontFamily=Helvetica;fontSize=11;fontColor=#232F3E;labelBackgroundColor=#FFFFFF;" edge="1" parent="layer-flow" source="r53" target="alb">
    <mxGeometry relative="1" as="geometry"/>
  </mxCell>
</object>
```

Data access (to a database, a queue, a bucket): tag `data-access` and `dashed=1`, also numbered.

```xml
<object id="e3" label="3 PostgreSQL (TLS)" tags="data-access">
  <mxCell style="edgeStyle=orthogonalEdgeStyle;jumpStyle=gap;html=1;endArrow=block;endFill=1;rounded=0;exitX=1;exitY=0.5;entryX=0;entryY=0.5;dashed=1;fontFamily=Helvetica;fontSize=11;fontColor=#232F3E;labelBackgroundColor=#FFFFFF;" edge="1" parent="layer-flow" source="alb" target="db">
    <mxGeometry relative="1" as="geometry"/>
  </mxCell>
</object>
```

Warnings: `connector needs orthogonalEdgeStyle, jumpStyle=gap and fontSize=11`,
`flowAnimation only on main-path edges`, `data-access edges must be dashed`.

## Layers

Every page has the same four layers, with these ids; the names follow the manifest language
(`Arquitetura`, `Fluxo`, `Seguranca`, `Legenda` in pt-BR). The validator reads the ids, not the names.

```xml
<mxCell id="0"/>
<mxCell id="1" value="Architecture" parent="0"/>
<mxCell id="layer-flow" value="Flow" parent="0"/>
<mxCell id="layer-security" value="Security" parent="0"/>
<mxCell id="layer-legend" value="Legend" parent="0"/>
```

| Layer | Holds |
|---|---|
| `1` | containers (AWS Cloud, Region, VPC, AZ, subnets, cluster) and icons |
| `layer-flow` | every connector |
| `layer-security` | trust boundaries and data-classification marks |
| `layer-legend` | the legend and the footer |

A layer groups only top-level cells: an icon inside a subnet stays on the subnet's layer. So a trust
boundary is an overlay on `layer-security` (`container=0`, `sa_kind="trust-boundary"`), not a
container. A layer may be empty on a page (Security on the DR page, for example).

Warning: `missing layer {layer-id}`.

## Pages and drill-down

Page ids are fixed: `overview`, `network`, `dr`, `detail-<container id>`; the page names follow the
manifest language. Ids are per page, so the same id (`alb`) may exist on two pages. Links, as
attributes of the `<object>` wrapper:

- the VPC: `link="data:page/id,network"`; the primary Region: `link="data:page/id,dr"`; a container
  with a detail page: `link="data:page/id,detail-<id>"`;
- every page except `overview` has a link back: a legend item with `link="data:page/id,overview"`.

Link only to a page the file has; when you add the `network` or `dr` page later, add its link on the
overview then. A link to a page that does not exist is an error, also with `--pages`. In an
exported single-page SVG the page link does
not navigate; in the editor, the lightbox and the presentation it does.

## Legend

One per page, on `layer-legend`: a frame with `sa_kind="legend"` and one item per row. The rows say
what the connector types mean (main path animated, data access dashed, others), what the numbers
mean, which group types the page uses and what the personal-data mark is. The rows also hold one
toggle link per layer and per tag in use. The JSON is XML-escaped (`&quot;`):

```xml
<object id="lg-l-flow" label="Show or hide the Flow layer" link="data:action/json,{&quot;actions&quot;:[{&quot;toggle&quot;:{&quot;layers&quot;:[&quot;layer-flow&quot;]}}]}">
  <mxCell style="text;html=1;align=left;verticalAlign=middle;whiteSpace=wrap;spacingLeft=8;fontFamily=Helvetica;fontSize=12;fontColor=#232F3E;" vertex="1" parent="layer-legend">
    <mxGeometry x="1046" y="190" width="288" height="26" as="geometry"/>
  </mxCell>
</object>
```

A tag toggle replaces the selector: `{"toggle":{"tags":["personal-data"]}}`. A toggle that names a layer
or a tag the page does not have does nothing when clicked.

```xml
<object id="legend" label="Legend" sa_kind="legend">
  <mxCell style="rounded=0;whiteSpace=wrap;html=1;fillColor=#FFFFFF;strokeColor=#232F3E;verticalAlign=top;align=left;spacingLeft=8;fontStyle=1;fontFamily=Helvetica;fontSize=12;fontColor=#232F3E;" vertex="1" parent="layer-legend">
    <mxGeometry x="1040" y="40" width="300" height="360" as="geometry"/>
  </mxCell>
</object>
```

Warnings: `no legend (sa_kind=legend)`, `toggle link names {layer|tag} {x}, which is not on this page`,
`toggle link is not valid JSON`.

## Footer

One per page, on `layer-legend`, `sa_kind="footer"`:

`System: <system> · Owner: <owner> · Version: <version> · Generated: <YYYY-MM-DD> · Source of truth: <repo>/<iac_path>`

(`Sistema`, `Dono`, `Versão`, `Gerado em`, `Fonte da verdade` in pt-BR.) The values come from the
manifest (`system`, `owner`, `version`, `repo`, `iac_path`); a missing one reads "a confirmar".

```xml
<object id="footer" label="Sistema: Pedidos · Dono: Time Pedidos · Versão: 1.0.0 · Gerado em: 2026-12-03 · Fonte da verdade: github.com/acme/orders/infra" sa_kind="footer">
  <mxCell style="text;html=1;align=left;verticalAlign=middle;whiteSpace=wrap;fontFamily=Helvetica;fontSize=12;fontColor=#232F3E;" vertex="1" parent="layer-legend">
    <mxGeometry x="0" y="520" width="1200" height="24" as="geometry"/>
  </mxCell>
</object>
```

Warning: `no footer (sa_kind=footer)`.

## Tooltips

Every component (an `<object>` with `component_id`) carries `owner`, `sla` and `runbook`, plus
`placeholders="1"` and a `tooltip` that reads them. The values come from the manifest; a pending one
is written as the pending value (below), never left out.

```xml
<object id="alb" label="ALB" component_id="web-alb" owner="Time Plataforma" sla="99,9% mensal" runbook="https://runbooks.example.com/alb" placeholders="1" tooltip="Dono: %owner%&lt;br&gt;SLA: %sla%&lt;br&gt;Runbook: %runbook%">
  <mxCell style="outlineConnect=0;dashed=0;verticalLabelPosition=bottom;verticalAlign=top;align=center;html=1;fontStyle=0;aspect=fixed;gradientColor=none;fillColor=#8C4FFF;strokeColor=none;pointerEvents=1;shape=mxgraph.aws4.application_load_balancer;fontFamily=Helvetica;fontSize=12;fontColor=#232F3E;" vertex="1" parent="vpc">
    <mxGeometry x="100" y="140" width="60" height="60" as="geometry"/>
  </mxCell>
</object>
```

The tooltip text is the manifest-language version of `Owner: %owner%<br>SLA: %sla%<br>Runbook: %runbook%`.

Warning: `component has no {owner|sla|runbook}` (when the attribute is absent or empty; "a confirmar"
counts as filled).

## Tags

The `tags` attribute, space separated, ids in English, lowercase with hyphens, never translated:

| Tag | On |
|---|---|
| `main-path` | the connectors of the main path |
| `data-access` | the connectors that read or write data |
| `personal-data` | components that hold personal data (the label says what: "Aurora - pedidos, dados pessoais") |
| `global` | global services |
| `external` | users, the internet, SaaS and other systems outside the cloud |

The legend text that describes a tag follows the manifest language.

## Language and pending values

Page names, layer names, legend, footer and tooltip text follow `manifest.language`; page ids, layer
ids, tag ids and `sa_kind` values never change. A value that is not known yet is "a confirmar"
(pt-BR) or "to be confirmed" (en), in the diagram and in the final message.

## Global services

CloudFront, Route 53, IAM, IAM Identity Center (`single_sign_on`), Organizations, Shield and Global
Accelerator (and WAF when it protects
CloudFront) sit inside the AWS Cloud container and outside the Region; tag them `global`. A Region
sits inside the AWS Cloud container.

Warnings: `global service {shape} must sit outside the Region`, `region is not inside the AWS Cloud container`.
