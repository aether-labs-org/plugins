# The pages of architecture.drawio

Provider-neutral contract; the shapes that realise it are in `aws/aws4-shapes.md`, the look in
`style.md`. A workspace has one file, `architecture/diagrams/architecture.drawio`, uncompressed XML,
with one `<diagram id=... name=...>` per page. The manifest vocabulary `diagrams` (`topology`,
`network`, `dataflow-security`, `dr`) does not change: it decides which pages exist.

| Page | `id` | Exists when | Covers the manifest views |
|---|---|---|---|
| Overview | `overview` | always | `topology`, `dataflow-security` |
| Network | `network` | some component lists `network` | `network` |
| DR | `dr` | some component lists `dr` | `dr` |
| Detail | `detail-<container id>` | optional: a container (a Kubernetes cluster, for example) whose detail would clutter the overview | none |

Every page has the four layers, a legend and a footer (`style.md`). Names of pages and layers follow
`manifest.language`; ids never change.

## Overview

- Outside the cloud account, on the left: users, the internet, SaaS and other external systems.
- Cloud account > region > virtual network > components. Zones and subnets are on the Network page.
- Global services (CDN, DNS, identity, edge protection) sit inside the account and outside the region.
- Flow reads left to right: source, edge or global, entry, compute, data.
- Every connector is numbered with its step (`1 HTTPS (TLS 1.2+)`); data access is numbered too.
  The main path has the tag `main-path` and is animated; data access has `data-access` and is dashed.
- At least one trust boundary (an overlay on the security layer). Where personal data lives, the
  component has the tag `personal-data` and its label says what data.
- Drill-down: the virtual network links to `network`, the primary region to `dr`, a container with a
  detail page to `detail-<id>`.
- Validator rules: every manifest component that lists `topology` appears, by `component_id`, on this
  page or on a `detail-*` page; every connector label starts with its step number; at least one
  `trust-boundary`.

## Network

- Account > region > virtual network (`cidr`) > zone > subnets (`cidr`). One zone per row; the tiers
  public, private-app, private-data are columns, so the flow runs left to right.
- Internet gateway on the left edge of the network, NAT per zone in the public subnet, private
  endpoints and links between networks (transit gateway, peering, VPN) visible.
- A link back to `overview`.
- Validator rules: subnet inside zone inside network inside region; subnet CIDRs inside the network
  CIDR and not overlapping; at least one `vpc` container. A design with no network component has no
  Network page and no network container.

## DR

- Primary and secondary regions (`role="primary"` and `role="secondary"`), the replication with its
  interval, the failover direction, RTO and RPO labels. A link back to `overview`.
- Validator rule: exactly one region with `role=primary`, at least one `role=secondary`.
- The page exists when some component lists `dr`. If a manifest requirement has RTO or RPO in its
  `measure`, the manifest has two or more `regions` and no component lists `dr`, the validator warns.

## All pages

Labels on every vertex, only shapes from the allowlists, `component_id` values that exist in the
manifest, every `sa_icon` embedded and in the icon catalog, no image URLs, every `k8s-namespace`
inside a `k8s-cluster`. Ids are unique per page (the same id may repeat across pages); every
`parent`, `source` and `target` exists on its page; a link `data:page/id,<id>` names a page of the
file. These are errors. Style deviations are warnings.

When the design has Kubernetes or third-party products (`kubernetes-shapes.md`,
`third-party-icons.md`):

- the Overview shows cluster > namespace > the workloads that are manifest components, and the
  third-party products (Kafka, Datadog, Argo CD...) where they run - a SaaS outside the account;
- the Network page places the cluster's nodes in the private subnets; a SaaS reached over the
  internet shows its egress path (NAT or PrivateLink);
- flows to and from Kafka topics are numbered on the Overview ("3 Kafka TLS - order-created") and so is
  every flow to a SaaS, which crosses a `trust-boundary` and says what data leaves;
- the DR page says how each stateful third-party product is replicated (MirrorMaker, snapshots) or that
  it is rebuilt.

## A request for some of the pages

When the request covers fewer pages than the manifest requires ("draw only the topology"), say which
pages the manifest requires, ask which to draw and follow the answer. Write only the chosen pages
without touching other pages already in the file, validate only those (`--pages`), and finish by
saying which pages are still missing for the architecture gate. When asking is not possible (the
environment has no question tool, or the request says not to ask), the request is the decision.
Inside the `architect` workflow every required page stays mandatory at the gate.

## Which format a workspace uses

If diagrams/architecture.drawio exists it is the diagram; otherwise the per-view files (topology.drawio, network.drawio, dataflow-security.drawio, dr.drawio) are.

A workspace that has only the per-view files keeps them: edit them in that format (the validator's
`--view` mode) and offer the migration once. Accepted, the migration writes `architecture.drawio`,
validates it, updates the links in the `docs` output, and deletes the old files and their exports only
after an explicit confirmation. When asking is not possible, do not migrate.
