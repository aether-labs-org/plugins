#!/usr/bin/env bash
# draw.io view validator and exporter (plan Task 4).
set -uo pipefail
fail=0
check() { if [ "$2" -eq 0 ]; then echo "  ok   $1"; else echo "  FAIL $1"; fail=1; fi; }
root="$(cd "$(dirname "$0")/.." && pwd)"
plugin="$root/plugins/solutions-architect"
v="$plugin/scripts/validate_drawio.py"
allow="$plugin/providers/aws/aws4-allowlist.txt"
fx="$root/tests/fixtures/sa/diagram"
man="$root/tests/fixtures/sa/manifest/valid/manifest.json"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT

[ "$(grep -c '^mxgraph\.aws4\.[A-Za-z0-9_]*$' "$allow")" -ge 400 ]; check "allowlist has 400+ aws4 shapes" $?
SA_PLUGIN_ROOT="$plugin" python3 "$root/tests/python/test_aws4_library.py" >"$tmp/unit.log" 2>&1
check "aws4 library generator unit tests" $?
[ "$fail" -eq 0 ] || sed 's/^/    /' "$tmp/unit.log"
lib="$plugin/providers/aws/aws4-library.tsv"
[ "$(wc -l < "$lib")" -ge 900 ]; check "aws4 library has 900+ current names" $?
grep -qx 'mxgraph.aws4.bedrock' "$allow" && grep -qx 'mxgraph.aws4.group_vpc2' "$allow" && grep -qx 'mxgraph.aws4.cloudwatch_2' "$allow"
check "allowlist has bedrock, group_vpc2 and cloudwatch_2" $?
[ "$(grep -cP '^mxgraph\.aws4\.(fargate\t#ED7100|aurora\t#C925D1)\t' "$lib")" -eq 2 ]; check "library carries category colours" $?
for view in topology network dataflow-security dr; do
  python3 "$v" "$fx/$view.drawio" --view "$view" --allowlist "$allow" --manifest "$man" >/dev/null
  check "valid $view view passes" $?
done

sed -e 's#parent="az-a"><mxGeometry x="20" y="200"#parent="vpc"><mxGeometry x="20" y="200"#' \
    -e 's#cidr="10.0.1.0/24"#cidr="10.1.1.0/24"#' \
    -e 's#application_load_balancer#made_up_shape#' \
    -e 's#component_id="web-alb"#component_id="ghost"#' "$fx/network.drawio" > "$tmp/network.drawio"
out="$(python3 "$v" "$tmp/network.drawio" --view network --allowlist "$allow" --manifest "$man")"; rc=$?
[ "$rc" -eq 1 ]; check "broken network view fails" $?
printf '%s\n' "$out" | grep -q 'made_up_shape is not in the AWS4 allowlist'; check "unknown shape reported" $?
printf '%s\n' "$out" | grep -q 'component_id ghost is not in the manifest'; check "orphan component reported" $?
printf '%s\n' "$out" | grep -q 'priv-a (subnet-private) is not inside a az'; check "containment reported" $?
printf '%s\n' "$out" | grep -q 'outside its VPC'; check "CIDR outside VPC reported" $?

sed -e 's#target="db"#target="ghost"#' -e 's#id="e1"#id="alb"#' "$fx/topology.drawio" > "$tmp/legacy-broken.drawio"
out="$(python3 "$v" "$tmp/legacy-broken.drawio" --view topology --allowlist "$allow" --manifest "$man")"; rc=$?
[ "$rc" -eq 1 ] && printf '%s\n' "$out" | grep -q 'duplicate id alb' && printf '%s\n' "$out" | grep -q 'target ghost does not exist'
check "legacy --view mode reports duplicate ids and missing targets" $?

sed 's#value="2 PostgreSQL over TLS"#value="PostgreSQL"#' "$fx/dataflow-security.drawio" > "$tmp/df.drawio"
out="$(python3 "$v" "$tmp/df.drawio" --view dataflow-security --allowlist "$allow")"
printf '%s
' "$out" | grep -q "label must start with its step number"
check "unnumbered flow reported" $?

sed 's#role="secondary"#role="standby"#' "$fx/dr.drawio" > "$tmp/dr.drawio"
out="$(python3 "$v" "$tmp/dr.drawio" --view dr --allowlist "$allow")"
printf '%s
' "$out" | grep -q "role=secondary"
check "dr view without secondary reported" $?

sed 's#component_id="orders-db"##' "$fx/topology.drawio" > "$tmp/top.drawio"
out="$(python3 "$v" "$tmp/top.drawio" --view topology --allowlist "$allow" --manifest "$man")"
printf '%s
' "$out" | grep -q "orders-db is missing from the topology view"
check "manifest component missing from topology reported" $?

printf 'not xml' > "$tmp/bad.drawio"
out="$(python3 "$v" "$tmp/bad.drawio" --view topology --allowlist "$allow")"
printf '%s\n' "$out" | head -1 | grep -q $'\tfail\t'
check "unreadable file fails cleanly" $?

# Kubernetes shapes and embedded third-party icons.
emb="$plugin/scripts/embed_icons.py"
kallow="$plugin/providers/kubernetes/kubernetes-allowlist.txt"
cat_json="$plugin/providers/icons/catalog.json"
kman="$fx/k8s/manifest.json"
vk() { python3 "$v" "$1" --view topology --allowlist "$allow" --allowlist "$kallow" --icons "$cat_json" --manifest "$kman"; }
[ "$(grep -c '^mxgraph\.kubernetes\.[a-z_0-9]*$' "$kallow")" -ge 30 ]; check "kubernetes allowlist has 30+ icons" $?

cp "$fx/k8s/topology.drawio" "$tmp/k8s.drawio"
out="$(vk "$tmp/k8s.drawio")"; rc=$?
[ "$rc" -eq 1 ] && printf '%s\n' "$out" | grep -q 'kafka: sa_icon apachekafka is not embedded - run embed_icons.py'
check "icon not embedded reported" $?

out="$(python3 "$emb" "$tmp/k8s.drawio" --catalog "$cat_json")"; rc=$?
[ "$rc" -eq 0 ] && printf '%s\n' "$out" | head -1 | grep -q $'^drawio-icons\tcorrectness\tpass\t'
check "embed_icons passes" $?
grep -q 'image=data:image/svg+xml,' "$tmp/k8s.drawio"; check "embed_icons writes a data URI" $?
vk "$tmp/k8s.drawio" >/dev/null; check "embedded k8s + third-party view passes" $?
cp "$tmp/k8s.drawio" "$tmp/k8s-once.drawio"
python3 "$emb" "$tmp/k8s.drawio" --catalog "$cat_json" >/dev/null
cmp -s "$tmp/k8s.drawio" "$tmp/k8s-once.drawio"; check "embed_icons is idempotent" $?

sed 's#sa_icon="datadog"#sa_icon="made_up_icon"#' "$fx/k8s/topology.drawio" > "$tmp/badicon.drawio"
out="$(python3 "$emb" "$tmp/badicon.drawio" --catalog "$cat_json")"; rc=$?
[ "$rc" -eq 1 ] && printf '%s\n' "$out" | grep -q 'made_up_icon is not in the icon catalog'
check "embed_icons rejects an unknown slug" $?
out="$(vk "$tmp/badicon.drawio")"
printf '%s\n' "$out" | grep -q 'sa_icon made_up_icon is not in the icon catalog'
check "validator rejects an unknown slug" $?

sed 's#shape=image;aspect=fixed#shape=image;image=https://example.com/kafka.svg;aspect=fixed#' "$tmp/k8s-once.drawio" > "$tmp/ext.drawio"
out="$(vk "$tmp/ext.drawio")"
printf '%s\n' "$out" | grep -q 'external image'
check "external image URL reported" $?

sed 's#prIcon=svc#prIcon=made_up#' "$tmp/k8s-once.drawio" > "$tmp/badk8s.drawio"
out="$(vk "$tmp/badk8s.drawio")"
printf '%s\n' "$out" | grep -q 'shape mxgraph.kubernetes.made_up is not in the Kubernetes allowlist'
check "unknown kubernetes icon reported" $?

sed 's#vertex="1" parent="eks"#vertex="1" parent="region"#' "$tmp/k8s-once.drawio" > "$tmp/ns.drawio"
out="$(vk "$tmp/ns.drawio")"
printf '%s\n' "$out" | grep -q 'ns (k8s-namespace) is not inside a k8s-cluster'
check "namespace outside a cluster reported" $?

out="$(PATH=/usr/bin:/bin bash "$plugin/scripts/export_drawio.sh" "$fx/topology.drawio" svg)"; rc=$?
[ "$rc" -eq 2 ] && printf '%s' "$out" | grep -q $'^drawio-export\tcorrectness\tskip\t'
check "export skips without draw.io Desktop" $?
# Multi-page architecture.drawio: structure errors and required pages (spec 5.10).
vm() { python3 "$v" "$1" --allowlist "$allow" --manifest "${2:-$man}"; }
arch="$fx/architecture.drawio"
out="$(vm "$arch")"; rc=$?
[ "$rc" -eq 0 ]; check "multi-page architecture.drawio passes" $?
printf '%s\n' "$out" | head -1 | grep -q $'^diagram\tcorrectness\tpass\t'; check "multi-page line 1 follows the sensor contract" $?
for view in topology dataflow-security network dr; do
  printf '%s\n' "$out" | grep -q "^diagram-$view"$'\tcorrectness\tpass\t'; check "multi-page covers the $view view" $?
done

sed 's#id="e2"#id="e1"#' "$arch" > "$tmp/dup.drawio"
out="$(vm "$tmp/dup.drawio")"; rc=$?
[ "$rc" -eq 1 ]; check "duplicate id fails" $?
printf '%s\n' "$out" | grep -q 'duplicate id e1'; check "duplicate id reported" $?

sed 's#target="db"#target="ghost"#' "$arch" > "$tmp/ghost.drawio"
out="$(vm "$tmp/ghost.drawio")"; rc=$?
[ "$rc" -eq 1 ] && printf '%s\n' "$out" | grep -q 'target ghost does not exist'; check "missing target reported" $?

sed 's#parent="vpc"#parent="nowhere"#' "$arch" > "$tmp/orphan.drawio"
out="$(vm "$tmp/orphan.drawio")"; rc=$?
[ "$rc" -eq 1 ] && printf '%s\n' "$out" | grep -q 'parent nowhere does not exist'; check "missing parent reported" $?

sed 's#data:page/id,network#data:page/id,nope#' "$arch" > "$tmp/link.drawio"
out="$(vm "$tmp/link.drawio")"; rc=$?
[ "$rc" -eq 1 ] && printf '%s\n' "$out" | grep -q 'links to page nope, which does not exist'; check "link to a missing page reported" $?

cat > "$tmp/drop.py" <<'PY'
import base64, re, sys, urllib.parse, zlib
src, dst, mode = sys.argv[1:4]
text = open(src, encoding="utf-8").read()
pages = re.findall(r"<diagram .*?</diagram>", text, re.S)
if mode == "no-dr":
    pages = [p for p in pages if 'id="dr"' not in p]
elif mode in ("overview-only", "overview-linked"):
    pages = [p for p in pages if 'id="overview"' in p]
    if mode == "overview-only":
        pages = [re.sub(r' link="data:page/id,[^"]*"', "", p) for p in pages]
elif mode == "compress":
    def squeeze(p):
        m = re.match(r"(<diagram [^>]*>)(<mxGraphModel>.*</mxGraphModel>)(</diagram>)", p, re.S)
        if 'id="overview"' not in p:
            return p
        raw = urllib.parse.quote(m.group(2), safe="").encode()
        comp = zlib.compressobj(9, zlib.DEFLATED, -15)
        return m.group(1) + base64.b64encode(comp.compress(raw) + comp.flush()).decode() + m.group(3)
    pages = [squeeze(p) for p in pages]
open(dst, "w", encoding="utf-8").write("<mxfile>\n" + "\n".join(pages) + "\n</mxfile>\n")
PY
python3 "$tmp/drop.py" "$arch" "$tmp/nodr.drawio" no-dr
out="$(vm "$tmp/nodr.drawio")"; rc=$?
[ "$rc" -eq 1 ] && printf '%s\n' "$out" | grep -q 'required page dr is missing'; check "missing required page reported" $?

python3 "$tmp/drop.py" "$arch" "$tmp/ov.drawio" overview-only
python3 "$v" "$tmp/ov.drawio" --pages overview --allowlist "$allow" --manifest "$man" >/dev/null
check "--pages overview validates only the overview, though the manifest requires network and dr" $?
python3 "$v" "$tmp/ov.drawio" --allowlist "$allow" --manifest "$man" >/dev/null; rc=$?
[ "$rc" -eq 1 ]; check "without --pages the overview alone fails the manifest" $?

python3 "$tmp/drop.py" "$arch" "$tmp/ovlink.drawio" overview-linked
out="$(python3 "$v" "$tmp/ovlink.drawio" --pages overview --allowlist "$allow" --manifest "$man")"; rc=$?
[ "$rc" -eq 1 ] && printf '%s\n' "$out" | grep -q 'links to page network, which does not exist'
check "--pages still reports a link to a page the file lacks" $?

python3 "$tmp/drop.py" "$arch" "$tmp/zip.drawio" compress
! grep -q 'id="overview"><mxGraphModel' "$tmp/zip.drawio"; check "compressed fixture really is compressed" $?
vm "$tmp/zip.drawio" >/dev/null; check "compressed page is read like a plain one" $?

vm "$fx/serverless/architecture.drawio" "$fx/serverless/manifest.json" >/dev/null
check "serverless design without a VPC passes" $?
# Style warnings (spec 5.10): the line 1 stays pass, the warnings are listed.
vw() { python3 "$v" "$1" --allowlist "$allow" --library "$lib" --manifest "${2:-$man}"; }
out="$(vw "$arch")"; rc=$?
[ "$rc" -eq 0 ] && ! printf '%s\n' "$out" | grep -q 'warn:'; check "styled architecture.drawio has no warnings" $?
out="$(vw "$fx/serverless/architecture.drawio" "$fx/serverless/manifest.json")"; rc=$?
[ "$rc" -eq 0 ] && ! printf '%s\n' "$out" | grep -q 'warn:'; check "styled serverless design has no warnings" $?

warncase() { # name, sed expression, expected warning text
  sed "$2" "$arch" > "$tmp/w.drawio"
  out="$(vw "$tmp/w.drawio")"; rc=$?
  [ "$rc" -eq 0 ] && printf '%s\n' "$out" | head -1 | grep -q $'\tpass\t.*style warning' \
    && printf '%s\n' "$out" | grep -qF "$3" || { printf '%s\n' "$out" | head -5; false; }
  check "$1" $?
}
warncase "wrong category colour warns" '/resIcon=mxgraph.aws4.rds/ s/fillColor=#C925D1/fillColor=#8C4FFF/' 'fill #8C4FFF is not its category colour #C925D1'
warncase "old shape name warns with the current one" 's#group_vpc2#group_vpc#' 'is deprecated, use mxgraph.aws4.group_vpc2'
warncase "connector without jumpStyle warns" 's#jumpStyle=gap;##' 'connector needs orthogonalEdgeStyle, jumpStyle=gap and fontSize=11'
warncase "global service inside the Region warns" '/id="r53"/ s/parent="cloud"/parent="region"/' 'global service mxgraph.aws4.route_53 must sit outside the Region'
warncase "retired icon warns" 's/resIcon=mxgraph.aws4.rds;/resIcon=mxgraph.aws4.data_pipeline;/' 'mxgraph.aws4.data_pipeline is not in the current library'
warncase "IAM Identity Center inside the Region warns" '/id="r53"/ s/parent="cloud"/parent="region"/; s/resIcon=mxgraph.aws4.route_53/resIcon=mxgraph.aws4.single_sign_on/' 'global service mxgraph.aws4.single_sign_on must sit outside the Region'
warncase "missing legend warns" 's# sa_kind="legend"##' 'page overview: no legend (sa_kind=legend)'
warncase "missing footer warns" 's# sa_kind="footer"##' 'no footer (sa_kind=footer)'
warncase "service icon without a white stroke warns" '/resIcon=mxgraph.aws4.rds/ s/strokeColor=#ffffff/strokeColor=none/' 'service icon needs strokeColor=#ffffff'
warncase "label above the icon warns" '/resIcon=mxgraph.aws4.rds/ s/verticalLabelPosition=bottom/verticalLabelPosition=top/' 'label must sit below the icon'
warncase "wrong text font warns" '/id="alb"/ s/fontFamily=Helvetica/fontFamily=Arial/' 'text must be fontFamily=Helvetica;fontSize=12;fontColor=#232F3E'
warncase "official group label colour warns" '/id="vpc"/ s/fontColor=#232F3E/fontColor=#AAB7B8/' 'group label must be fontColor=#232F3E'
warncase "animation outside the main path warns" 's#tags="data-access"#tags="data-access" #; /id="e3"/ s/dashed=1;/dashed=1;flowAnimation=1;/' 'flowAnimation only on main-path edges'
warncase "data-access edge not dashed warns" '/id="e3"/ s/dashed=1;//' 'data-access edges must be dashed'
warncase "component without an owner warns" '/id="alb"/ s/ owner="[^"]*"//' 'component has no owner'
warncase "toggle link to a missing layer warns" 's#&quot;layer-flow&quot;#\&quot;layer-nope\&quot;#' 'toggle link names layer layer-nope, which is not on this page'
warncase "toggle link to a missing tag warns" 's#&quot;personal-data&quot;#\&quot;no-such-tag\&quot;#' 'toggle link names tag no-such-tag, which is not on this page'

sed 's#id="cloud" label="AWS Cloud" sa_kind="account"#id="cloud" label="AWS Cloud" sa_kind="zone"#' "$arch" > "$tmp/w.drawio"
out="$(vw "$tmp/w.drawio")"
printf '%s\n' "$out" | grep -qF 'region is not inside the AWS Cloud container'; check "region outside the AWS Cloud warns" $?

sed -e 's#Arquitetura#Architecture#g' -e 's#Fluxo#Flow#g' -e 's#Seguranca#Security#g' -e 's#Legenda#Legend#g' "$arch" > "$tmp/en.drawio"
out="$(vw "$tmp/en.drawio")"; rc=$?
[ "$rc" -eq 0 ] && ! printf '%s\n' "$out" | grep -q 'warn:'; check "English layer and page names give no warning" $?

sed 's#id="layer-security" value="Seguranca"#id="layer-secure" value="Seguranca"#; s#parent="layer-security"#parent="layer-secure"#' "$arch" > "$tmp/w.drawio"
out="$(vw "$tmp/w.drawio")"
printf '%s\n' "$out" | grep -qF 'page overview: missing layer layer-security'; check "missing layer warns" $?

python3 - "$man" "$tmp/dr-manifest.json" <<'PY'
import json, sys
m = json.load(open(sys.argv[1]))
m["regions"] = ["sa-east-1", "us-east-1"]
m["requirements"][1]["measure"] = "RTO 1 h, RPO 15 min"
m["components"] = json.load(open(sys.argv[1].replace("valid/manifest.json", "../diagram/serverless/manifest.json")))["components"]
json.dump(m, open(sys.argv[2], "w"))
PY
out="$(vw "$fx/serverless/architecture.drawio" "$tmp/dr-manifest.json")"; rc=$?
[ "$rc" -eq 0 ] && printf '%s\n' "$out" | grep -qF 'warn: manifest: RTO/RPO recorded with more than one region but no component lists dr'
check "RTO/RPO with two regions and no dr page warns" $?

for view in topology network dataflow-security dr; do
  python3 "$v" "$fx/$view.drawio" --view "$view" --allowlist "$allow" --library "$lib" --manifest "$man" >/dev/null
  check "legacy $view view still passes with --library" $?
  ! python3 "$v" "$fx/$view.drawio" --view "$view" --allowlist "$allow" --library "$lib" --manifest "$man" | grep -q 'warn'
  check "legacy $view view prints no style warnings" $?
done

# Finding 5: a component drawn on a detail-* page counts for the topology rule, also with --pages overview.
python3 - "$arch" "$tmp/detail.drawio" <<'PY'
import sys
import xml.etree.ElementTree as ET
tree = ET.parse(sys.argv[1])
root = tree.getroot()
ov = next(d for d in root.findall("diagram") if d.get("id") == "overview")
cells = ov.find("mxGraphModel").find("root")
for el in list(cells):
    inner = el.find("mxCell") if el.tag == "object" else el
    if el.get("id") == "db" or (inner is not None and "db" in (inner.get("source"), inner.get("target"))):
        cells.remove(el)
detail = ET.fromstring(
    '<diagram id="detail-data" name="Dados"><mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/>'
    '<object id="db" label="RDS" component_id="orders-db"><mxCell style="text;html=1;" vertex="1" parent="1">'
    '<mxGeometry x="0" y="0" width="60" height="60" as="geometry"/></mxCell></object></root></mxGraphModel></diagram>')
root.append(detail)
tree.write(sys.argv[2], encoding="unicode")
PY
python3 "$v" "$tmp/detail.drawio" --pages overview --allowlist "$allow" --manifest "$man" >/dev/null
check "--pages overview counts a component drawn on a detail page" $?

# Finding 6: a malformed toggle link never fails the gate.
sed 's#data:action/json,{&quot;actions&quot;:\[{&quot;toggle&quot;:{&quot;layers&quot;:\[&quot;layer-flow&quot;\]}}\]}#data:action/json,{\&quot;actions\&quot;:null}#' "$arch" > "$tmp/nulltoggle.drawio"
grep -q 'actions&quot;:null' "$tmp/nulltoggle.drawio"; check "null-actions fixture really has the null toggle" $?
out="$(python3 "$v" "$tmp/nulltoggle.drawio" --allowlist "$allow" --library "$lib" --manifest "$man" 2>&1)"; rc=$?
[ "$rc" -eq 0 ] && ! printf '%s\n' "$out" | grep -q Traceback; check "toggle link with null actions does not crash the validator" $?
# Export per page (spec 5.11): a stub drawio records its arguments and writes the output file.
mkdir -p "$tmp/bin" "$tmp/exp"
cat > "$tmp/bin/drawio" <<'STUB'
#!/bin/sh
echo "$*" >> "$CALLS"
while [ $# -gt 0 ]; do
  if [ "$1" = "-o" ]; then shift; echo stub > "$1"; break; fi
  shift
done
STUB
chmod +x "$tmp/bin/drawio"
cp "$fx/architecture.drawio" "$tmp/exp/architecture.drawio"
cp "$fx/topology.drawio" "$tmp/exp/topology.drawio"
out="$(CALLS="$tmp/calls" PATH="$tmp/bin:/usr/bin:/bin" bash "$plugin/scripts/export_drawio.sh" "$tmp/exp/architecture.drawio" svg)"; rc=$?
[ "$rc" -eq 0 ] && printf '%s\n' "$out" | head -1 | grep -q $'^drawio-export\tcorrectness\tpass\texported 3 page(s)'
check "multi-page export reports 3 pages" $?
[ -s "$tmp/exp/architecture.overview.svg" ] && [ -s "$tmp/exp/architecture.network.svg" ] && [ -s "$tmp/exp/architecture.dr.svg" ]
check "multi-page export writes one file per page id" $?
[ "$(grep -c -e '-p [123] ' "$tmp/calls")" -eq 3 ]; check "multi-page export selects each page by its 1-based index" $?
: > "$tmp/calls"
out="$(CALLS="$tmp/calls" PATH="$tmp/bin:/usr/bin:/bin" bash "$plugin/scripts/export_drawio.sh" "$tmp/exp/topology.drawio" svg)"; rc=$?
[ "$rc" -eq 0 ] && [ -s "$tmp/exp/topology.drawio.svg" ] && ! grep -q -e ' -p ' "$tmp/calls"
check "single-page export keeps <file>.<fmt> and selects no page" $?
cp "$fx/serverless/architecture.drawio" "$tmp/exp/one/architecture.drawio" 2>/dev/null || { mkdir -p "$tmp/exp/one"; cp "$fx/serverless/architecture.drawio" "$tmp/exp/one/architecture.drawio"; }
: > "$tmp/calls"
CALLS="$tmp/calls" PATH="$tmp/bin:/usr/bin:/bin" bash "$plugin/scripts/export_drawio.sh" "$tmp/exp/one/architecture.drawio" svg >/dev/null
[ -s "$tmp/exp/one/architecture.overview.svg" ] && [ ! -e "$tmp/exp/one/architecture.drawio.svg" ]
check "single-page architecture.drawio exports architecture.overview.svg" $?
exit $fail
