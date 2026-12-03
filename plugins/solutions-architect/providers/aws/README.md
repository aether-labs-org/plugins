# AWS4 shapes

`aws4-allowlist.txt` lists the shape names `validate_drawio.py` accepts, one per line as
`mxgraph.aws4.<name>`. `aws4-library.tsv` lists the current names with their category colour
(`mxgraph.aws4.<name>`, TAB, `fillColor` or `none`, TAB, palette); the validator reads it through
`--library` to check icon colours and to flag old names. Both are generated from the installed
draw.io Desktop (32.7.4 here; on macOS use `/Applications/draw.io.app/Contents/Resources/app.asar`)
by reading the `Sidebar.prototype.addAWS4<X>Palette` functions, without the legacy `AWS4b` ones.
The `Retired` palette (icons of retired services) goes to the allowlist only, so those icons warn:

```bash
python3 providers/aws/scripts/build_aws4_library.py /snap/drawio/current/app/resources/app.asar \
  --allowlist providers/aws/aws4-allowlist.txt --library providers/aws/aws4-library.tsv
```

Do not hand-edit either file. The allowlist is every palette name plus the names already in the file,
so a name that was valid before stays valid. A name present in the allowlist and absent from the
TSV is old: the validator warns and suggests the current one when it has the same prefix
(`cloudwatch` to `cloudwatch_2`, `group_vpc` to `group_vpc2`).

XML patterns: `skills/diagram/references/aws/aws4-shapes.md`. Style: `skills/diagram/references/style.md`.
The price map for the estimate is `price-map.json`.
