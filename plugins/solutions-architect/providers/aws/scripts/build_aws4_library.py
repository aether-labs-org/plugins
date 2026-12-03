#!/usr/bin/env python3
"""Build the AWS4 shape library from an installed draw.io Desktop.

Usage: build_aws4_library.py <app.asar|app.min.js> --allowlist <aws4-allowlist.txt> --library <aws4-library.tsv>
Reads the Sidebar.prototype.addAWS4<X>Palette functions (not the legacy AWS4b ones) and writes:
  - the TSV  mxgraph.aws4.<name> TAB <fill> TAB <palette>, sorted, current names only (the Retired
    palette is left out, so a retired service icon warns like an old name);
  - the allowlist: every palette name, Retired included, plus the names already in the file (old
    names stay valid).
Line 1 follows the sensor contract. Exit 0 pass, 2 usage error.
"""
import argparse
import bisect
import json
import re
import struct
import sys

BUNDLE = "/drawio/src/main/webapp/js/app.min.js"
PALETTE = re.compile(r"Sidebar\.prototype\.addAWS4([A-Z][A-Za-z]*)Palette\s*=\s*function")
ANY_PROTO = re.compile(r"Sidebar\.prototype\.[A-Za-z0-9_$]+\s*=")
ASSIGN = re.compile(r"(?<![\w$.])([A-Za-z_$][\w$]*)\s*=\s*(?:[A-Za-z_$][\w$]*\s*\+\s*)?\"([^\"]*fillColor=[^\"]*)\"")
ENTRY = re.compile(
    r"createVertexTemplateEntry\(\s*(?P<var>[A-Za-z_$][\w$]*)(?:\(\s*\"(?P<color>#[0-9A-Fa-f]{6})\"\s*\))?"
    r"\s*\+\s*\"(?P<lit>[^\"]*)\""
    r"(?:\s*\+\s*(?P<var2>[A-Za-z_$][\w$]*)\s*\+\s*\"(?P<lit2>[^\"]*)\")?")
NAME = re.compile(r"^\.?([A-Za-z0-9_]+)")
FILL = re.compile(r"fillColor=(#[0-9A-Fa-f]{6}|none)")
PREFIX = "mxgraph.aws4."


def read_bundle(path):
    """Return the app.min.js text of an app.asar, or the text of any other file."""
    with open(path, "rb") as fh:
        data = fh.read()
    if not path.endswith(".asar"):
        return data.decode("utf-8", errors="replace")
    _, pickle_size, _, json_size = struct.unpack("<4I", data[:16])
    header = json.loads(data[16:16 + json_size])
    node = header
    for part in BUNDLE.strip("/").split("/"):
        node = node["files"][part]
    start = 8 + pickle_size + int(node["offset"])
    return data[start:start + node["size"]].decode("utf-8", errors="replace")


def palette_entries(js):
    """Map mxgraph.aws4.<name> to (fill, palette) for the current AWS4 palettes."""
    protos = [m.start() for m in ANY_PROTO.finditer(js)]
    entries = {}
    for m in PALETTE.finditer(js):
        i = bisect.bisect_right(protos, m.start())
        body = js[m.start():protos[i] if i < len(protos) else len(js)]
        prefix_fill = {}
        for a in ASSIGN.finditer(body):
            fill = FILL.search(a.group(2))
            if fill:
                prefix_fill.setdefault(a.group(1), fill.group(1))
        for e in ENTRY.finditer(body):
            lit, lit2 = e.group("lit"), e.group("lit2")
            if lit2 is not None and lit.endswith(("resIcon=", "grIcon=")):
                name = NAME.match(lit2)
                fill = FILL.search(lit2)
            elif lit2 is None and not lit.endswith("="):
                name = NAME.match(lit)
                fill = FILL.search(lit)
            else:
                continue
            if not name or (lit2 is None and name.group(1) == "resourceIcon"):
                continue
            fill = fill.group(1) if fill else (e.group("color") or prefix_fill.get(e.group("var"), ""))
            full = PREFIX + name.group(1)
            if full not in entries or (not entries[full][0] and fill):
                entries[full] = (fill, m.group(1))
    return entries


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("bundle")
    ap.add_argument("--allowlist", required=True)
    ap.add_argument("--library", required=True)
    a = ap.parse_args()
    try:
        entries = palette_entries(read_bundle(a.bundle))
    except (OSError, KeyError, ValueError, struct.error) as exc:
        print(f"aws4-library\tcorrectness\tfail\t{a.bundle} is not a readable draw.io bundle: {exc}")
        sys.exit(2)
    if not entries:
        print(f"aws4-library\tcorrectness\tfail\tno AWS4 palettes found in {a.bundle}")
        sys.exit(2)
    try:
        with open(a.allowlist, encoding="utf-8") as fh:
            old = {ln.strip() for ln in fh if ln.strip()}
    except FileNotFoundError:
        old = set()
    current = {n: v for n, v in entries.items() if v[1] != "Retired"}
    allow = sorted(old | set(entries))
    with open(a.allowlist, "w", encoding="utf-8") as fh:
        fh.write("".join(f"{n}\n" for n in allow))
    with open(a.library, "w", encoding="utf-8") as fh:
        fh.write("".join(f"{n}\t{current[n][0]}\t{current[n][1]}\n" for n in sorted(current)))
    kept = len(old - set(entries))
    print(f"aws4-library\tcorrectness\tpass\t{len(current)} current names, {len(entries) - len(current)} retired; "
          f"allowlist {len(allow)} ({kept} kept from before)")


if __name__ == "__main__":
    main()
