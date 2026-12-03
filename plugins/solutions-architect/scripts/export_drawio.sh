#!/usr/bin/env bash
# Export a .drawio file to png|svg|pdf with the diagram XML embedded (stays editable).
# Usage: export_drawio.sh <file.drawio> [png|svg|pdf]
#   one page  -> writes <file>.drawio.<fmt> beside it.
#   many pages -> writes <file without .drawio>.<page id>.<fmt> beside it, one per page (drawio -p is 1-based).
# Sensor contract line 1. Exit 0 pass / 1 fail / 2 skip (draw.io Desktop not installed).
set -uo pipefail
id=drawio-export
class=correctness
src="$1"; fmt="${2:-svg}"
if ! command -v drawio >/dev/null 2>&1; then
  printf '%s\t%s\t%s\t%s\n' "$id" "$class" skip "draw.io Desktop CLI not found - install it from https://github.com/jgraph/drawio-desktop/releases; the .drawio file is still the deliverable"
  exit 2
fi
src_abs="$(cd "$(dirname "$src")" && pwd)/$(basename "$src")"
dir="$(dirname "$src_abs")"
work="$dir"
tmp=""
# The snap build of draw.io can only read and write non-hidden paths under $HOME.
bin="$(command -v drawio)"
case "$bin:$(readlink -f "$bin")" in
  /snap/*|*/snap)
    case "$src_abs" in
      "$HOME"/.*|"$HOME"/*/.*) tmp=1 ;;
      "$HOME"/*) ;;
      *) tmp=1 ;;
    esac ;;
esac
if [ -n "$tmp" ]; then
  work="$(mktemp -d "$HOME/sa-drawio-export.XXXXXX")"
  cp "$src_abs" "$work/"
fi
base="$(basename "$src_abs")"
in="$work/$base"
stem="${base%.drawio}"

# One entry per <diagram>, in file order: its id, or page<n> when it has none.
ids=()
n=0
while IFS= read -r tag; do
  n=$((n + 1))
  pid="$(printf '%s' "$tag" | sed -n 's/.* id="\([^"]*\)".*/\1/p')"
  ids+=("${pid:-page$n}")
done < <(grep -o '<diagram[ >][^>]*>\|<diagram>' "$in")

if [ "${#ids[@]}" -le 1 ] && ! printf '%s\n' "${ids[0]:-}" | grep -qE '^(overview|network|dr|detail-.+)$'; then
  timeout 120 drawio -x -f "$fmt" -e -b 10 -o "$in.$fmt" "$in" >/dev/null 2>&1
  if [ -s "$in.$fmt" ]; then
    [ -n "$tmp" ] && mv "$in.$fmt" "$src_abs.$fmt" && rm -rf "$work"
    printf '%s\t%s\t%s\t%s\n' "$id" "$class" pass "exported $src_abs.$fmt with the diagram embedded"
    exit 0
  fi
  [ -n "$tmp" ] && rm -rf "$work"
  printf '%s\t%s\t%s\t%s\n' "$id" "$class" fail "draw.io produced no $fmt for $src"
  printf '  guidance: open %s in draw.io; if it fails to load, re-run the diagram validator first.\n' "$src"
  exit 1
fi

done_list=""
i=0
for pid in "${ids[@]}"; do
  i=$((i + 1))
  out="$work/$stem.$pid.$fmt"
  timeout 120 drawio -x -f "$fmt" -e -b 10 -p "$i" -o "$out" "$in" >/dev/null 2>&1
  if [ ! -s "$out" ]; then
    [ -n "$tmp" ] && rm -rf "$work"
    printf '%s\t%s\t%s\t%s\n' "$id" "$class" fail "draw.io produced no $fmt for page $pid of $src"
    printf '  guidance: open %s in draw.io; if it fails to load, re-run the diagram validator first.\n' "$src"
    exit 1
  fi
  [ -n "$tmp" ] && mv "$out" "$dir/$stem.$pid.$fmt"
  done_list="${done_list:+$done_list, }$stem.$pid.$fmt"
done
[ -n "$tmp" ] && rm -rf "$work"
printf '%s\t%s\t%s\t%s\n' "$id" "$class" pass "exported ${#ids[@]} page(s) beside $src_abs with the diagram embedded: $done_list"
exit 0
