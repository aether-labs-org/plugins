#!/usr/bin/env python3
"""Validate a solutions-architect draw.io file.

Usage: validate_drawio.py <file.drawio> [--view <topology|network|dataflow-security|dr> | --pages <p1,p2>]
                          --allowlist <aws4-allowlist.txt> [--allowlist <kubernetes-allowlist.txt>]
                          [--icons <catalog.json>] [--manifest <manifest.json>] [--library <aws4-library.tsv>]
With --view it checks one single-page view file (legacy v0.3 format). Without it, it checks every page of an
architecture.drawio (overview, network, dr, detail-*), or only those named by --pages.
Line 1 follows the sensor contract. Exit 0 pass, 1 fail, 2 usage error.
"""
import argparse
import base64
import collections
import ipaddress
import json
import re
import sys
import urllib.parse
import xml.etree.ElementTree as ET
import zlib

AWS4 = re.compile(r"(?:shape|resIcon|grIcon)=(mxgraph\.aws4\.[A-Za-z0-9_]+)")
K8S = re.compile(r"shape=mxgraph\.kubernetes\.icon2?(?:;|$)")
PR_ICON = re.compile(r"(?:^|;)prIcon=([A-Za-z0-9_]+)")
IMAGE = re.compile(r"(?:^|;)image=([^;]*)")
EDGE_LABEL = re.compile(r"^\s*\d+[.)]?\s+\S")
CONTAINMENT = {"subnet-public": "az", "subnet-private": "az", "az": "vpc", "vpc": "region"}


Page = collections.namedtuple("Page", "id name cells duplicates")
PAGE_VIEWS = {"overview": ["topology", "dataflow-security"], "network": ["network"], "dr": ["dr"]}
VIEW_PAGE = {"topology": "overview", "dataflow-security": "overview", "network": "network", "dr": "dr"}


def _model(diagram):
    model = diagram if diagram.tag == "mxGraphModel" else diagram.find("mxGraphModel")
    if model is None and (diagram.text or "").strip():
        raw = zlib.decompress(base64.b64decode(diagram.text.strip()), -15)
        model = ET.fromstring(urllib.parse.unquote(raw.decode("utf-8")))
    if model is None:
        raise ValueError("no <mxGraphModel> element")
    return model


def _page(diagram):
    cells, duplicates = {}, []
    for el in _model(diagram).find("root"):
        if el.tag in ("object", "UserObject"):
            inner = el.find("mxCell")
            attrs = dict(el.attrib)
            label = attrs.get("label", "")
        else:
            inner, attrs, label = el, {}, el.get("value", "")
        if inner is None:
            continue
        cid = el.get("id")
        if cid in cells and cid not in duplicates:
            duplicates.append(cid)
        cells[cid] = {"id": cid, "attrs": attrs, "label": re.sub(r"<[^>]+>", " ", label or "").strip(),
                      "style": inner.get("style", "") or "", "parent": inner.get("parent"),
                      "source": inner.get("source"), "target": inner.get("target"),
                      "vertex": inner.get("vertex") == "1", "edge": inner.get("edge") == "1"}
    pid = diagram.get("id") or diagram.get("name") or ""
    return Page(pid, diagram.get("name") or pid, cells, duplicates)


def load_pages(path):
    """Every page of a draw.io file, each as Page(id, name, cells, duplicates); compressed pages are inflated."""
    root = ET.parse(path).getroot()
    diagrams = [root] if root.tag == "mxGraphModel" else root.findall("diagram")
    if not diagrams:
        raise ValueError("no <diagram> element")
    return [_page(d) for d in diagrams]


def load_cells(path):
    return load_pages(path)[0].cells


def required_pages(manifest):
    """Pages the manifest requires: the overview always, network and dr when a component lists them."""
    listed = {v for c in manifest.get("components", []) for v in c.get("diagrams", [])}
    return {"overview"} | ({"network"} & listed) | ({"dr"} & listed)


def ancestors(cells, cid):
    seen, cur = [], cells.get(cid, {}).get("parent")
    while cur and cur in cells and cur not in seen:
        seen.append(cur)
        cur = cells[cur]["parent"]
    return seen


def validate(cells, view, allow, manifest, icons=None, present=None):
    """Legacy single-view rules. `present` is the set of component ids that count as drawn for the
    topology rule (default: those in `cells`)."""
    return check_common(cells, allow, manifest, icons) + check_view(cells, view, manifest, present)


def check_common(cells, allow, manifest, icons):
    errs = []
    for c in cells.values():
        for name in AWS4.findall(c["style"]):
            if name not in allow:
                errs.append(f"cell {c['id']}: shape {name} is not in the AWS4 allowlist")
        if K8S.search(c["style"]):
            for icon in PR_ICON.findall(c["style"]):
                if f"mxgraph.kubernetes.{icon}" not in allow:
                    errs.append(f"cell {c['id']}: shape mxgraph.kubernetes.{icon} is not in the Kubernetes allowlist")
        image = (IMAGE.findall(c["style"]) or [""])[0]
        if image.startswith(("http://", "https://")):
            errs.append(f"cell {c['id']}: external image {image} - use sa_icon so the view opens offline")
        slug = c["attrs"].get("sa_icon")
        if slug:
            if icons is not None and slug not in icons:
                errs.append(f"cell {c['id']}: sa_icon {slug} is not in the icon catalog")
            elif not image.startswith("data:image/svg+xml,"):
                errs.append(f"cell {c['id']}: sa_icon {slug} is not embedded - run embed_icons.py")
        if c["vertex"] and not c["label"]:
            errs.append(f"cell {c['id']}: vertex has no label")
    kinds = {cid: c["attrs"].get("sa_kind") for cid, c in cells.items()}
    for cid, kind in kinds.items():
        if kind == "k8s-namespace" and "k8s-cluster" not in [kinds.get(a) for a in ancestors(cells, cid)]:
            errs.append(f"cell {cid} (k8s-namespace) is not inside a k8s-cluster")
    if manifest is not None:
        known = {c["id"] for c in manifest.get("components", [])}
        for cid in sorted(component_ids(cells) - known):
            errs.append(f"component_id {cid} is not in the manifest")
    return errs


def component_ids(cells):
    return {c["attrs"]["component_id"] for c in cells.values() if c["attrs"].get("component_id")}


def check_view(cells, view, manifest, present=None):
    errs = []
    kinds = {cid: c["attrs"].get("sa_kind") for cid, c in cells.items()}
    if view == "topology" and manifest is not None:
        drawn = component_ids(cells) if present is None else present
        for comp in sorted(manifest.get("components", []), key=lambda c: c["id"]):
            if "topology" in comp.get("diagrams", []) and comp["id"] not in drawn:
                errs.append(f"manifest component {comp['id']} is missing from the topology view")
    if view == "network":
        for cid, kind in kinds.items():
            need = CONTAINMENT.get(kind)
            if need and need not in [kinds.get(a) for a in ancestors(cells, cid)]:
                errs.append(f"cell {cid} ({kind}) is not inside a {need}")
        nets = {}
        for cid, c in cells.items():
            if c["attrs"].get("cidr"):
                try:
                    nets[cid] = ipaddress.ip_network(c["attrs"]["cidr"], strict=True)
                except ValueError:
                    errs.append(f"cell {cid}: invalid cidr {c['attrs']['cidr']}")
        for cid, net in nets.items():
            if kinds.get(cid, "").startswith("subnet"):
                vpcs = [a for a in ancestors(cells, cid) if kinds.get(a) == "vpc" and a in nets]
                if vpcs and not net.subnet_of(nets[vpcs[0]]):
                    errs.append(f"subnet {cid} {net} is outside its VPC {nets[vpcs[0]]}")
        subnets = sorted((cid, n) for cid, n in nets.items() if kinds.get(cid, "").startswith("subnet"))
        for i, (a, na) in enumerate(subnets):
            for b, nb in subnets[i + 1:]:
                if na.overlaps(nb):
                    errs.append(f"subnets {a} {na} and {b} {nb} overlap")
        if not any(k == "vpc" for k in kinds.values()):
            errs.append("network view has no container with sa_kind=vpc")
    if view == "dataflow-security":
        edges = [c for c in cells.values() if c["edge"]]
        if not edges:
            errs.append("dataflow view has no flows")
        for e in edges:
            if not EDGE_LABEL.match(e["label"]):
                errs.append(f"flow {e['id']}: label must start with its step number, e.g. '1 HTTPS'")
        if "trust-boundary" not in kinds.values():
            errs.append("dataflow view has no container with sa_kind=trust-boundary")
    if view == "dr":
        roles = [c["attrs"].get("role") for c in cells.values() if kinds.get(c["id"]) == "region"]
        if roles.count("primary") != 1 or roles.count("secondary") < 1:
            errs.append("dr view needs one region with role=primary and at least one with role=secondary")
    return errs


PAGE_LINK = re.compile(r"^data:page/id,(.+)$")


def check_structure(page, pages_known):
    """Errors that make a page unusable: repeated ids, dangling references, links to pages that do not exist."""
    errs = [f"duplicate id {d}" for d in page.duplicates]
    for c in page.cells.values():
        for key in ("parent", "source", "target"):
            ref = c[key]
            if ref is not None and ref not in page.cells:
                errs.append(f"cell {c['id']} {key} {ref} does not exist")
        link = PAGE_LINK.match(c["attrs"].get("link", ""))
        if link and pages_known is not None and link.group(1) not in pages_known:
            errs.append(f"cell {c['id']} links to page {link.group(1)}, which does not exist")
    return errs


def page_views(pid):
    if pid in PAGE_VIEWS:
        return PAGE_VIEWS[pid]
    return []


def validate_pages(pages, allow, manifest, icons, wanted):
    """Multi-page mode. Returns (rows, problems): rows are (view id, ok, page id), problems are strings."""
    by_id = {p.id: p for p in pages}
    problems, rows = [], []
    if wanted is not None:
        selected, required, known = list(wanted), list(wanted), None
    else:
        required = sorted(required_pages(manifest)) if manifest is not None else []
        selected = [p.id for p in pages] + [r for r in required if r not in by_id]
        known = set(by_id)
    for pid in required:
        if pid not in by_id:
            view = PAGE_VIEWS[pid][0] if pid in PAGE_VIEWS and manifest is not None else None
            why = f"the manifest lists components in {view}" if view else "requested with --pages"
            problems.append((pid, None, f"required page {pid} is missing ({why})"))
    detail_ids = {c for pid, p in by_id.items() if pid.startswith("detail-") and (wanted is None or pid in wanted)
                  for c in component_ids(p.cells)}
    for pid in selected:
        page = by_id.get(pid)
        if page is None:
            continue
        msgs = [(None, e) for e in check_structure(page, known)]
        msgs += [(None, e) for e in check_common(page.cells, allow, manifest, icons)]
        for view in page_views(pid):
            present = component_ids(page.cells) | detail_ids if view == "topology" else None
            msgs += [(view, e) for e in check_view(page.cells, view, manifest, present)]
        for view, e in msgs:
            problems.append((pid, view, f"page {pid}: {e}"))
    for pid in selected:
        views = page_views(pid) or [f"detail-{pid[len('detail-'):]}" if pid.startswith("detail-") else pid]
        for view in views:
            bad = any(pr[0] == pid and pr[1] in (None, view) for pr in problems)
            rows.append((f"diagram-{view}", not bad, pid, pid not in by_id))
    return rows, [m for _, _, m in problems]


def read_inputs(a):
    allow = set()
    for path in a.allowlist:
        with open(path, encoding="utf-8") as fh:
            allow |= {ln.strip() for ln in fh if ln.strip()}
    icons = manifest = None
    if a.icons:
        with open(a.icons, encoding="utf-8") as fh:
            icons = json.load(fh)
    if a.manifest:
        with open(a.manifest, encoding="utf-8") as fh:
            manifest = json.load(fh)
    return allow, icons, manifest


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("file")
    mode = ap.add_mutually_exclusive_group()
    mode.add_argument("--view", choices=["topology", "network", "dataflow-security", "dr"])
    mode.add_argument("--pages")
    ap.add_argument("--allowlist", required=True, action="append")
    ap.add_argument("--icons")
    ap.add_argument("--manifest")
    ap.add_argument("--library")
    a = ap.parse_args()
    sid = f"diagram-{a.view}" if a.view else "diagram"
    try:
        pages = load_pages(a.file)
    except (ET.ParseError, ValueError, OSError, zlib.error) as exc:
        print(f"{sid}\tcorrectness\tfail\t{a.file} is not a readable draw.io file: {exc}")
        print("  guidance: regenerate the file as draw.io XML (mxfile > diagram > mxGraphModel).")
        sys.exit(1)
    allow, icons, manifest = read_inputs(a)
    if a.view:
        cells = pages[0].cells
        errs = validate(cells, a.view, allow, manifest, icons)
        if errs:
            print(f"{sid}\tcorrectness\tfail\t{len(errs)} problem(s) in {a.file}")
            for e in errs[:15]:
                print(f"  {e}")
            print("  guidance: fix the cells listed above in the XML; containers carry sa_kind, components carry")
            print("  component_id, and both live on an <object> wrapper around the mxCell.")
            sys.exit(1)
        n = sum(1 for c in cells.values() if c["vertex"])
        print(f"{sid}\tcorrectness\tpass\t0 problems in {n} vertices ({a.file})")
        sys.exit(0)
    wanted = [p.strip() for p in a.pages.split(",") if p.strip()] if a.pages else None
    rows, errs = validate_pages(pages, allow, manifest, icons, wanted)
    if errs:
        print(f"diagram\tcorrectness\tfail\t{len(errs)} problem(s) in {a.file}")
    else:
        k = len(wanted) if wanted is not None else len(pages)
        print(f"diagram\tcorrectness\tpass\t0 problems in {k} page(s) ({a.file})")
    for view_id, ok, pid, missing in rows:
        print(f"{view_id}\tcorrectness\t{'pass' if ok else 'fail'}\tpage {pid}" + (" (missing)" if missing else ""))
    for e in errs[:15]:
        print(f"  {e}")
    if errs:
        print("  guidance: fix the cells listed above; ids are unique per page, every parent, source and target must")
        print("  exist on the same page, and a page link must name a page of the file.")
        sys.exit(1)
    sys.exit(0)


if __name__ == "__main__":
    main()
