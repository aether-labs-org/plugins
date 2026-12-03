# solutions-architect — padrão de estilo dos diagramas AWS: plano de implementação

> **Para agentes:** SUB-SKILL OBRIGATÓRIA: use superpowers:subagent-driven-development ou
> superpowers:executing-plans para executar este plano tarefa a tarefa. Os passos usam checkbox
> (`- [ ]`) para acompanhamento.

**Objetivo:** a skill `diagram` passa a gerar um único `architecture.drawio` com páginas condicionais,
no padrão de estilo do checklist, e o validador passa a pegar erros estruturais e a avisar desvios de
estilo.

**Arquitetura:** o estilo fica em `skills/diagram/references/style.md`; os padrões de shape continuam
nas referências por provedor. A biblioteca AWS4 (allowlist e cores) é gerada a partir do draw.io
instalado. `validate_drawio.py` ganha um modo multipágina e mantém o modo legado de hoje
(`--view`); o restante do plugin passa a ler `architecture.drawio` quando ele existe.

**Stack:** Python 3 (stdlib), Bash, XML do draw.io, Markdown (skills).

**Spec:** `docs/specs/2026-12-03-sa-diagram-style-design.md` (aprovada em 2026-12-03). Leia a spec
inteira antes da Task 1; as seções citadas como §N são dela.

## Restrições globais

- Scripts só com a stdlib do Python. Linha 1 da saída: `id<TAB>classe<TAB>status<TAB>resumo`. Código de
  saída: 0 pass, 1 fail, 2 uso (no export: 2 skip).
- Testes e fixtures existentes não mudam. Exceção única, intencional: o `path`/`focus` dos graders de
  arquivo das evals (Task 8).
- Arquivos protegidos (`docs/adr/`, `AGENTS.md`, `CLAUDE.md`, `.agents/bmax.yml`, `.agents/bin/`,
  `docs/review.md`, `docs/architecture.md`) não são editados pelo executor. A ADR-0004 é da sessão
  principal com o humano (Task 9).
- Nenhum comando Bash pode ter `aws` como palavra seguida de espaço (o hook D13 bloqueia; ex.:
  `ls providers/aws providers/...`). Caminhos como `providers/aws/aws4-allowlist.txt` passam.
- Nenhum `claude -p`, `claude plugin eval` ou outra execução paga sem aprovação do usuário.
- `SKILL.md`: descrição com 150–400 caracteres, no máximo 250 linhas, em inglês. Artefatos gerados
  seguem `manifest.language`.
- Nada em `plugins/solutions-architect/` referencia outro plugin.
- Valores fixos (§5.6, §5.7):
  - texto de vértice `fontFamily=Helvetica;fontSize=12;fontColor=#232F3E`;
  - texto de conector `fontFamily=Helvetica;fontSize=11;fontColor=#232F3E;labelBackgroundColor=#FFFFFF`;
  - conector `edgeStyle=orthogonalEdgeStyle;jumpStyle=gap;html=1;endArrow=block;endFill=1`;
  - ids de página `overview`, `network`, `dr`, `detail-<id do contêiner>`;
  - ids de camada `1` (Arquitetura), `layer-flow`, `layer-security`, `layer-legend`;
  - tags `main-path`, `data-access`, `personal-data`, `global`, `external`;
  - `sa_kind="legend"` e `sa_kind="footer"`;
  - atributos de componente `owner`, `sla`, `runbook`, com `placeholders="1"` e `tooltip`;
  - valor pendente "a confirmar" (pt-BR) ou "to be confirmed" (en).
- Cores de categoria: Compute/Containers `#ED7100`; Storage `#7AA116`; Database/Developer Tools
  `#C925D1`; Networking/Analytics `#8C4FFF`; Application Integration/Management `#E7157B`; Security
  `#DD344C`; AI/ML `#01A88D`; General `#232F3D`. O valor por nome vem de `aws4-library.tsv` (Task 1).
- draw.io de referência: 32.7.4, em `/snap/drawio/current/app/resources/app.asar`.
- Rodar testes com evidência: `sh .agents/bin/bmax run -- bash tests/<arquivo>_test.sh`. Não rodar
  `make check` a cada edição.

## Foco da revisão

Situações que a spec implica e que um usuário vai encontrar; cada uma tem teste na tarefa indicada.

1. **Página comprimida.** O usuário abriu e salvou o arquivo no draw.io com compressão: cada página é
   texto deflate+base64. O validador deve ler todas as páginas assim (Task 2).
2. **Mesmo id em páginas diferentes.** No draw.io os ids são por página: `alb` na visão geral e na Rede
   é válido. Só id repetido na mesma página reprova (Task 2).
3. **Manifest em inglês.** Nomes de página e camada em inglês ("Overview", "Flow"): o validador olha
   ids, não nomes, e não avisa nada (Task 3).
4. **Link de toggle quebrado.** Um item da legenda aponta para camada ou tag que não existe na página:
   o clique não faz nada. O validador avisa (Task 3).
5. **Workspace com os dois formatos.** `architecture.drawio` e os 4 arquivos antigos coexistem: todos
   os consumidores usam a mesma regra, `architecture.drawio` vale (Task 8).

---

### Task 1: Biblioteca AWS4 gerada (allowlist e cores)

**Arquivos:**
- Criar: `plugins/solutions-architect/providers/aws/scripts/build_aws4_library.py`
- Criar: `plugins/solutions-architect/providers/aws/README.md`
- Criar (gerado): `plugins/solutions-architect/providers/aws/aws4-library.tsv`
- Modificar (gerado): `plugins/solutions-architect/providers/aws/aws4-allowlist.txt`
- Criar: `tests/python/test_aws4_library.py`, `tests/fixtures/sa/diagram/aws4-palette-sample.js`
- Modificar: `tests/sa_diagram_test.sh` (roda o teste unitário)

**Interfaces:**
- Produz a CLI `build_aws4_library.py <app.asar|app.min.js> --allowlist <txt> --library <tsv>`. A linha 1
  é `aws4-library<TAB>correctness<TAB>pass<TAB><n> current names; allowlist <m> (<k> kept from before)`.
- Produz `read_bundle(path: str) -> str`. Com `.asar`, lê o header (uint32 4, uint32 tamanho do
  pickle, uint32, uint32 tamanho do JSON, JSON; offsets relativos a `8 + tamanho do pickle`) e devolve
  `/drawio/src/main/webapp/js/app.min.js`. Com outro arquivo, lê como texto.
- Produz `palette_entries(js: str) -> dict[str, tuple[str, str]]`, que mapeia `mxgraph.aws4.<nome>`
  para `(fillColor | "none" | "", nome do palette)`. Só considera
  `Sidebar.prototype.addAWS4<X>Palette`, com X começando por maiúscula (ignora `addAWS4b...`), e
  tolera espaço e quebra de linha em `Palette=\nfunction` e em `"+ d+"`.
- Produz o TSV `mxgraph.aws4.<nome><TAB><fill><TAB><Palette>`, ordenado, sem cabeçalho, só com nomes
  atuais.
- Produz a allowlist com o mesmo formato de hoje: os nomes atuais ∪ os nomes já presentes no arquivo.

- [ ] **Passo 1: escrever a fixture e o teste que falha**

  `aws4-palette-sample.js` copia a sintaxe real dos palettes do draw.io 32.7.4 (veja §1.2 F1). Deve ter:
  - um palette `Compute` com o prefixo `e=b+"...fillColor=#ED7100;strokeColor=#ffffff;..."` e a entrada
    `e+"resourceIcon;resIcon="+d+".lambda;"`;
  - um palette `SecurityIdentityCompliance` com a entrada `"+ d+".secrets_manager;"` (espaço) e
    prefixo `#DD344C`;
  - um `addAWS4GroupsPalette=\nfunction` com `grIcon="+c+".group_vpc2;strokeColor=#8C4FFF;fillColor=none`;
  - um `addAWS4bComputePalette` com `resIcon="+d+".old_thing;"`.

  `tests/python/test_aws4_library.py` (unittest, carrega o script por `SA_PLUGIN_ROOT`, como em
  `test_price_lookup.py`):
  - `test_prefix_colour`: `entries["mxgraph.aws4.lambda"] == ("#ED7100", "Compute")`.
  - `test_spaced_concat`: `entries["mxgraph.aws4.secrets_manager"][0] == "#DD344C"`.
  - `test_groups_newline`: `"mxgraph.aws4.group_vpc2" in entries`.
  - `test_aws4b_ignored`: `"mxgraph.aws4.old_thing" not in entries`.
  - `test_union_keeps_old`: rodar a CLI com uma allowlist temporária contendo `mxgraph.aws4.cloudwatch`
    e conferir que a linha continua no arquivo escrito e que ela não aparece no TSV.

- [ ] **Passo 2: rodar e ver falhar**

  `SA_PLUGIN_ROOT=plugins/solutions-architect python3 tests/python/test_aws4_library.py` deve falhar
  com `FileNotFoundError` ou `ModuleNotFoundError` (o script não existe).

- [ ] **Passo 3: implementar `build_aws4_library.py`**

  Resolva o fill de cada entrada assim:
  1. Divida o JS nos corpos das funções de palette.
  2. Dentro de cada corpo, guarde as atribuições de prefixo `x=...` que contêm `fillColor=`.
  3. Cada entrada `createVertexTemplateEntry(<var>+"..."` herda o fill do prefixo `<var>`.
  4. Um `fillColor=` literal dentro da própria entrada prevalece sobre o prefixo.

- [ ] **Passo 4: rodar o teste e ver passar**

- [ ] **Passo 5: gerar a partir do draw.io instalado**

  ```bash
  python3 plugins/solutions-architect/providers/aws/scripts/build_aws4_library.py \
    /snap/drawio/current/app/resources/app.asar \
    --allowlist plugins/solutions-architect/providers/aws/aws4-allowlist.txt \
    --library plugins/solutions-architect/providers/aws/aws4-library.tsv
  ```

  O resultado esperado:
  - o TSV tem 900 linhas ou mais;
  - a allowlist tem 990 linhas ou mais e ainda contém as 516 originais (`comm -23` com a versão do git
    sai vazio);
  - `grep -P '^mxgraph\.aws4\.(lambda\t#ED7100|aurora\t#C925D1|bedrock\t#01A88D|application_load_balancer\t#8C4FFF)\t' aws4-library.tsv`
    devolve 4 linhas;
  - a allowlist contém `bedrock`, `group_vpc2` e `cloudwatch_2`.

  Se os números divergirem muito, pare e relate antes de seguir.

- [ ] **Passo 6: escrever `providers/aws/README.md`**

  No mesmo formato de `providers/kubernetes/README.md`. Deve ter:
  - o comando do Passo 5;
  - a versão do draw.io, 32.7.4, e o caminho no macOS;
  - "do not hand-edit";
  - a regra: um nome presente na allowlist e ausente do TSV é antigo e gera aviso no validador.

- [ ] **Passo 7: ligar o teste ao suite e rodar**

  Em `tests/sa_diagram_test.sh`, acrescente uma checagem que rode o teste unitário (padrão de
  `sa_finops_test.sh:11`). Depois rode
  `sh .agents/bin/bmax run -- bash tests/sa_diagram_test.sh` e
  `sh .agents/bin/bmax run -- bash tests/sa_structure_test.sh`. Os dois devem passar inteiros.

- [ ] **Passo 8: commit**, só se o usuário escolheu commits por tarefa (veja "Execução").

---

### Task 2: Validador — modo multipágina e erros estruturais

**Arquivos:**
- Modificar: `plugins/solutions-architect/scripts/validate_drawio.py`
- Criar: `tests/fixtures/sa/diagram/architecture.drawio`
- Criar: `tests/fixtures/sa/diagram/serverless/manifest.json`, `tests/fixtures/sa/diagram/serverless/architecture.drawio`
- Modificar: `tests/sa_diagram_test.sh`

**Interfaces:**
- Consome a allowlist da Task 1 (`bedrock`, `group_vpc2`, `cloudwatch_2` válidos).
- Produz a CLI
  `validate_drawio.py <file> [--view V | --pages P1,P2] --allowlist A [--allowlist B] [--icons C] [--manifest M] [--library L]`.
  Com `--view`, é o modo legado, com a saída de hoje byte a byte. Sem `--view`, é o modo multipágina.
  `--library` é aceito e ignorado até a Task 3.
- Produz `Page = namedtuple("Page", "id name cells duplicates")` e `load_pages(path) -> list[Page]`.
  Lê todas as `<diagram>`, descomprime cada página como hoje faz `load_cells`, e `duplicates` lista os
  ids repetidos na página. `load_cells(path)` continua existindo e devolve as células da 1ª página.
- Produz `PAGE_VIEWS = {"overview": ["topology", "dataflow-security"], "network": ["network"], "dr": ["dr"]}`.
- Produz `required_pages(manifest: dict) -> set[str]`, que devolve `{"overview"}` mais `network` e `dr`
  quando algum componente os lista em `diagrams`.
- Saída do modo multipágina:
  - linha 1: `diagram<TAB>correctness<TAB>pass|fail<TAB><n> problem(s) in <file>` ou
    `0 problems in <k> page(s) (<file>)`;
  - depois, uma linha por visão coberta: `diagram-<view><TAB>correctness<TAB>pass|fail<TAB>page <id>`;
    a página `detail-x` gera `diagram-detail-x`;
  - por fim, os problemas indentados (até 15) e o `guidance`.
- Mensagens de erro exatas:
  - `page {p}: duplicate id {id}`;
  - `page {p}: cell {id} {parent|source|target} {valor} does not exist`;
  - `page {p}: cell {id} links to page {alvo}, which does not exist`;
  - `required page {p} is missing (the manifest lists components in {view})`.
  As mensagens das regras de hoje ganham o prefixo `page {p}: ` no modo multipágina.
- Regras por página:
  - `overview`: as de topology mais as de dataflow-security, de hoje (todo conector numerado; ao menos
    um `trust-boundary`);
  - `network` e `dr`: as de hoje;
  - `detail-*`: só as comuns;
  - para a regra de topology, um componente numa página `detail-*` conta como presente;
  - com `--pages`, só essas páginas são validadas e exigidas.

- [ ] **Passo 1: escrever as fixtures**

  `architecture.drawio` usa o manifest `tests/fixtures/sa/manifest/valid/manifest.json` (`web-alb` em
  topology/network/dataflow-security; `orders-db` em topology/dr). Ela já segue a §5 inteira, porque a
  Task 3 exige 0 avisos nela:
  - **Página `overview`:**
    - camadas `1`/`layer-flow`/`layer-security`/`layer-legend`;
    - AWS Cloud (`sa_kind="account"`) > Region > VPC (`link="data:page/id,network"`), com `web-alb` e
      `orders-db` dentro; Route 53 dentro da Cloud e fora da Region; usuários fora da Cloud;
    - Region com `link="data:page/id,dr"`;
    - conectores numerados como `<object>`, com `tags="main-path"` e `flowAnimation=1`, e um
      `tags="data-access"` com `dashed=1`;
    - uma fronteira de confiança sobreposta na `layer-security`;
    - `orders-db` com `tags="personal-data"`;
    - legenda com links de toggle para `layer-flow`, `layer-security` e a tag `personal-data`;
    - rodapé;
    - `owner`/`sla`/`runbook`/`placeholders="1"`/`tooltip` nos componentes.
  - **Página `network`:**
    - Cloud > Region > VPC `10.0.0.0/16` > AZ a e b > subnets pública e privada com CIDRs;
    - `alb` com o mesmo id usado na overview (Foco 2), IGW e NAT;
    - link de volta `data:page/id,overview`.
  - **Página `dr`:** duas Regions com `role` primary/secondary, `orders-db` nas duas e replicação
    numerada.

  Use as cores e os estilos de §5.6.

  `serverless/` traz um manifest com 3 componentes (`orders-api` API Gateway, `orders-fn` Lambda,
  `orders-table` DynamoDB), todos com `diagrams: ["topology", "dataflow-security"]`, e um
  `architecture.drawio` só com a página `overview`, sem VPC.

- [ ] **Passo 2: escrever os testes que falham** em `tests/sa_diagram_test.sh`

  Cada um usa `vm() { python3 "$v" "$1" --allowlist "$allow" --manifest "${2:-$man}"; }`.
  - `vm architecture.drawio`: exit 0; a linha 1 casa `^diagram\tcorrectness\tpass\t`; há linhas
    `diagram-topology`, `diagram-dataflow-security`, `diagram-network` e `diagram-dr` com `pass`.
  - Um `id` repetido na mesma página (sed numa cópia) dá exit 1 e `duplicate id`.
  - Um `target` trocado por `ghost` dá `target ghost does not exist`.
  - Um `parent` trocado por `nowhere` dá `parent nowhere does not exist`.
  - `data:page/id,network` trocado por `data:page/id,nope` dá `links to page nope, which does not exist`.
  - Sem a página `dr` (removida com python numa cópia) dá `required page dr is missing`.
  - A mesma cópia sem `dr` e sem `network`, com `--pages overview`, dá exit 0.
  - O `alb` repetido entre as páginas `overview` e `network` não gera `duplicate id` (o arquivo
    original passa).
  - Com a página `overview` comprimida (deflate raw + base64 de `quote(xml)`, como o draw.io), o
    arquivo passa (Foco 1).
  - `vm serverless/architecture.drawio serverless/manifest.json` dá exit 0, sem VPC.
  - Todas as checagens legadas que já existem continuam iguais e passando.

- [ ] **Passo 3: rodar e ver falhar** (o modo multipágina ainda não existe).

- [ ] **Passo 4: implementar** `load_pages`, `required_pages`, as checagens estruturais e o despacho
  por página em `validate_drawio.py`. O modo `--view` chama o código de hoje sem mudança de saída.

- [ ] **Passo 5: rodar** `sh .agents/bin/bmax run -- bash tests/sa_diagram_test.sh`; tudo deve
  passar.

- [ ] **Passo 6: commit** (condicional).

---

### Task 3: Validador — avisos de estilo

**Arquivos:**
- Modificar: `plugins/solutions-architect/scripts/validate_drawio.py`, `tests/sa_diagram_test.sh`

**Interfaces:**
- Consome `load_pages` e `Page` (Task 2) e `aws4-library.tsv` (Task 1).
- Produz `load_library(path: str) -> dict[str, str]` (nome → fill).
- Produz `deprecated_hint(name: str, library: dict) -> str | None`. Se `name` está fora da biblioteca,
  devolve o primeiro nome da biblioteca, em ordem, que começa com `name` e cujo resto casa `^_?\d+$`
  (`cloudwatch` → `cloudwatch_2`, `group_vpc` → `group_vpc2`).
- Produz `style_warnings(page: Page, library: dict | None) -> list[str]`.
- Saída: a linha 1 e as linhas por visão continuam `pass` quando só há avisos. O resumo ganha
  `; <n> style warning(s)`, e vêm até 15 linhas `  warn: <msg>`. Os avisos valem também no modo
  `--view`.
- Mensagens exatas (os testes procuram estes trechos):
  - `cell {id}: text must be fontFamily=Helvetica;fontSize=12;fontColor=#232F3E`
  - `edge {id}: connector needs orthogonalEdgeStyle, jumpStyle=gap and fontSize=11`
  - `edge {id}: flowAnimation only on main-path edges`
  - `edge {id}: data-access edges must be dashed`
  - `cell {id}: {shape} fill {got} is not its category colour {want}`, só com `--library`
  - `cell {id}: service icon needs strokeColor=#ffffff`
  - `cell {id}: label must sit below the icon`
  - `cell {id}: {shape} is deprecated, use {hint}`, só com `--library`; sem dica, `{shape} is not in the current library`
  - `cell {id}: group label must be fontColor=#232F3E`, para `sa_kind` em account/region/vpc/az/subnet-*
  - `cell {id}: region is not inside the AWS Cloud container`
  - `cell {id}: global service {shape} must sit outside the Region`
  - `page {p}: no legend (sa_kind=legend)` / `page {p}: no footer (sa_kind=footer)` / `page {p}: missing layer {layer-id}`
  - `cell {id}: component has no {owner|sla|runbook}`. Só dispara quando o atributo está ausente; "a confirmar" conta como presente.
  - `cell {id}: toggle link names {layer|tag} {x}, which is not on this page` (Foco 4)
  - `manifest: RTO/RPO recorded with more than one region but no component lists dr`. Só com
    `--manifest`: algum `measure` de NFR contém `RTO` ou `RPO`, `regions` tem 2 ou mais e nenhum
    componente lista `dr` (§5.1).
- Os serviços globais são `cloudfront`, `route_53`, `identity_and_access_management`,
  `iam_identity_center`, `organizations`, `shield` e `global_accelerator`. Confirme cada nome em
  `aws4-library.tsv`. Um nome ausente sai da lista, com uma nota no relatório: não invente nome.
- Para ler o link de toggle, interprete o JSON depois de `data:action/json,`. Os seletores
  `layers`/`tags` de cada ação são comparados com os ids de camada e as tags da página.

- [ ] **Passo 1: escrever os testes que falham**

  Todos com `--library "$lib"`.
  - `architecture.drawio` e `serverless/architecture.drawio` dão exit 0 e nenhuma linha `warn:`.
  - Numa cópia, `fillColor=#C925D1` do Aurora trocado por `#8C4FFF` dá `fill #8C4FFF is not its category colour #C925D1`.
  - `cloudwatch_2` trocado por `cloudwatch` dá `is deprecated, use mxgraph.aws4.cloudwatch_2`. Se a
    fixture não tem CloudWatch, use `group_vpc2` → `group_vpc`.
  - `jumpStyle=gap;` removido de um conector dá `connector needs`.
  - O Route 53 com `parent` trocado para a Region dá `global service mxgraph.aws4.route_53 must sit outside the Region`.
  - O objeto `sa_kind="legend"` removido dá `no legend`.
  - Os nomes de camada trocados para inglês dão 0 avisos (Foco 3).
  - O toggle de `layer-flow` trocado por `layer-nope` dá `toggle link names layer layer-nope` (Foco 4).
  - Um manifest temporário com 2 regiões, NFR `RTO 1 h, RPO 15 min` e nenhum `dr` em `diagrams`, mais
    o `serverless/architecture.drawio` adaptado, dá exit 0 e o aviso `no component lists dr`.
  - Todas as fixtures legadas continuam com exit 0 (os avisos não reprovam).

- [ ] **Passo 2: rodar e ver falhar.**
- [ ] **Passo 3: implementar** `load_library`, `deprecated_hint` e `style_warnings`, e ligar à saída.
- [ ] **Passo 4: rodar** `sh .agents/bin/bmax run -- bash tests/sa_diagram_test.sh`; tudo deve
  passar.
- [ ] **Passo 5: commit** (condicional).

---

### Task 4: Manifest — campos opcionais

**Arquivos:**
- Modificar: `plugins/solutions-architect/scripts/validate_manifest.py`, `tests/sa_manifest_test.sh`

**Interfaces:**
- Produz a regra: `system`, `owner`, `repo` e `version` no topo, e `owner`, `sla` e `runbook` em
  `components[]`, quando presentes, são string não vazia.
- Produz as mensagens de erro `{campo} must be a non-empty string` e
  `component {id}: {campo} must be a non-empty string`.

- [ ] **Passo 1: testes que falham** em `sa_manifest_test.sh`
  - O manifest válido acrescido de `system`, `owner`, `repo`, `version` e de
    `owner`/`sla`/`runbook` num componente dá exit 0.
  - `"owner": 3` no topo dá exit 1 e `owner must be a non-empty string`.
  - `"sla": ""` num componente dá `component web-alb: sla must be a non-empty string`.
  - O manifest válido original continua passando (já testado).
- [ ] **Passo 2: rodar e ver falhar.**
- [ ] **Passo 3: implementar** em `validate()`.
- [ ] **Passo 4: rodar** `sh .agents/bin/bmax run -- bash tests/sa_manifest_test.sh`.
- [ ] **Passo 5: commit** (condicional).

---

### Task 5: Export por página

**Arquivos:**
- Modificar: `plugins/solutions-architect/scripts/export_drawio.sh`, `tests/sa_diagram_test.sh`

**Interfaces:**
- Produz este comportamento:
  - Arquivo com 1 `<diagram>`: igual a hoje, `<arquivo>.<fmt>`.
  - Arquivo com mais de 1: para cada página i, `drawio -x -f <fmt> -e -b 10 -p <índice> -o <saída>`,
    com a saída em `<dir>/<nome sem .drawio>.<id da página>.<fmt>`.
  - Linha 1: `drawio-export<TAB>correctness<TAB>pass<TAB>exported <n> page(s) ...`.
  - Confira em `drawio --help` se o índice começa em 0 ou 1 e registre no relatório (§8).
  - O caminho temporário do snap continua valendo para cada página.

- [ ] **Passo 1: teste que falha.** Crie em `$tmp/bin/drawio` um stub que grava um arquivo no caminho
  depois de `-o` e anexa os argumentos a `$tmp/calls`. Com `PATH="$tmp/bin:/usr/bin:/bin"`:
  - exportar `architecture.drawio` (cópia em `$tmp`) cria `architecture.overview.svg`,
    `architecture.network.svg` e `architecture.dr.svg`, e a linha 1 diz `exported 3 page(s)`;
  - exportar `topology.drawio` cria `topology.drawio.svg`;
  - o teste de `skip` existente continua como está.
- [ ] **Passo 2: rodar e ver falhar.**
- [ ] **Passo 3: implementar.** Leia os ids de página com `grep -o '<diagram [^>]*id="[^"]*"'` (ordem
  do arquivo).
- [ ] **Passo 4: rodar** `sh .agents/bin/bmax run -- bash tests/sa_diagram_test.sh`.
- [ ] **Passo 5: commit** (condicional).

---

### Task 6: Referências da skill — `style.md` como fonte única

**Arquivos:**
- Criar: `plugins/solutions-architect/skills/diagram/references/style.md`
- Modificar: `skills/diagram/references/aws/aws4-shapes.md`, `skills/diagram/references/views.md`,
  `skills/diagram/references/kubernetes-shapes.md`, `skills/diagram/references/third-party-icons.md`
- Modificar: `tests/sa_structure_test.sh`

**Interfaces:**
- Consome `aws4-library.tsv` (Task 1) e as mensagens do validador (Tasks 2–3), para os textos baterem.
- Produz `style.md` em inglês, com estas seções e o conteúdo de §5.2, §5.3, §5.6 e §5.7:
  - Text;
  - Group labels, com o desvio para `#232F3E` explicado em uma linha;
  - Service and resource icons, com a tabela de categorias e as regras de `strokeColor`;
  - Connectors, com o XML de um conector `main-path` e de um `data-access`;
  - Layers, com o XML das 4 camadas;
  - Pages and drill-down;
  - Legend, com o XML de um item de toggle com `&quot;`;
  - Footer;
  - Tooltips;
  - Tags;
  - Language and pending values;
  - Global services.
- Produz `views.md` reescrito como contrato das páginas (§5.1, §5.3–5.5), neutro de provedor, com a
  regra de pedido parcial e a regra de detecção de formato (frase exata na Task 8).
- Produz `aws4-shapes.md` com estas mudanças:
  - grupos com o estilo oficial, `fontColor=#232F3E` e `fontFamily=Helvetica`;
  - AWS Cloud com o estilo completo;
  - VPC com `group_vpc2`;
  - fronteira de confiança como sobreposição na `layer-security`;
  - a tabela de serviços ganha a coluna Category;
  - `cloudwatch` passa a `cloudwatch_2`;
  - Bedrock ganha `resIcon=mxgraph.aws4.bedrock`;
  - um exemplo de ícone de serviço (Aurora `#C925D1`, `strokeColor=#ffffff`) e um de recurso (ALB);
  - texto e conectores passam a remeter a `style.md`, sem repetir regras.
- Produz `kubernetes-shapes.md` e `third-party-icons.md` com o fragmento de texto nos exemplos e
  remissão a `style.md`; as tabelas e o catálogo não mudam.

- [ ] **Passo 1: teste que falha** em `sa_structure_test.sh`: todo `mxgraph.aws4.*` citado em
  `skills/` está em `aws4-library.tsv`, ou seja, nenhum nome antigo. Hoje ele falha por `cloudwatch` e
  `group_vpc`.
- [ ] **Passo 2: rodar e ver falhar:** `sh .agents/bin/bmax run -- bash tests/sa_structure_test.sh`.
- [ ] **Passo 3: escrever** `style.md` e ajustar as quatro referências.
- [ ] **Passo 4: conferir os padrões com o validador.** Monte, num arquivo temporário fora do repo,
  uma página com os blocos XML de `style.md` e `aws4-shapes.md` (camadas, um grupo de cada tipo, um
  ícone de serviço, um de recurso, dois conectores, legenda e rodapé). Rode
  `validate_drawio.py <tmp> --pages overview --allowlist ... --library ...` e espere 0 avisos de
  estilo. Erros de regra de visão (ex.: falta de `trust-boundary`) podem ser resolvidos incluindo o
  bloco correspondente.
- [ ] **Passo 5: rodar** `sa_structure_test.sh` e `sa_diagram_test.sh`; ambos devem passar.
- [ ] **Passo 6: commit** (condicional).

---

### Task 7: `SKILL.md` da `diagram`

**Arquivos:**
- Modificar: `plugins/solutions-architect/skills/diagram/SKILL.md`

**Interfaces:**
- Consome as CLIs das Tasks 2, 3 e 5, as referências da Task 6 e os campos da Task 4.
- Produz o procedimento, em inglês, nesta ordem:
  1. Leia `manifest`, os ADRs aceitos, `references/views.md`, `references/style.md` e
     `references/aws/aws4-shapes.md` (mais as de k8s e terceiros quando couber).
  2. Detecte o formato pela regra exata da Task 8. Num workspace legado, edite os 4 arquivos e ofereça
     a migração uma vez. A migração gera `architecture.drawio`, valida e atualiza os links do `docs`;
     os arquivos antigos e seus exports só saem com confirmação explícita. Sem como perguntar, não
     migre.
  3. Calcule as páginas exigidas a partir de `diagrams`. Se o pedido cobre menos páginas, diga quais o
     manifest exige, pergunte e siga a resposta. Sem como perguntar, o pedido vale como a decisão.
  4. Campos ausentes (`system`, `owner`, `repo`, `version`; por componente `owner`, `sla`,
     `runbook`): faça uma rodada de perguntas pela interface, com até 4 perguntas por rodada. Para o
     SLA, sugira o `measure` dos NFRs do ADR do componente. Grave as respostas no manifest; "don't
     know" deixa o campo ausente. Sem como perguntar, use "a confirmar".
  5. Escreva as páginas em `architecture/diagrams/architecture.drawio`, sem tocar em páginas não
     pedidas que já existam.
  6. Rode `embed_icons.py` quando houver `sa_icon`.
  7. Valide com `validate_drawio.py architecture/diagrams/architecture.drawio --allowlist <aws4> --allowlist <k8s> --icons <catalog> --library ${CLAUDE_PLUGIN_ROOT}/providers/aws/aws4-library.tsv --manifest architecture/manifest.json`,
     com `--pages` no pedido parcial. Corrija erros até `pass`. Corrija os avisos ou justifique cada um
     na mensagem final.
  8. Escreva o C4 em Mermaid (sem mudança).
  9. Exporte com `export_drawio.sh`.
  10. Atualize `diagrams` no manifest.
  11. Na mensagem final, liste os campos "a confirmar" e as páginas que faltam para o gate.
- A descrição continua com 150–400 caracteres e mantém "draw.io", "AWS4", "topology", "network",
  "data flow", "DR", "manifest.json" e "else the drawio skill", que o eval `diagram-trigger` cobre.
  O arquivo tem no máximo 250 linhas. `allowed-tools` não muda (os mesmos 3 scripts).
- Produz o exit gate: `validate_drawio.py` passa em modo multipágina com `--manifest`, ou, num
  workspace legado, em cada visão com `--view`.

- [ ] **Passo 1: reescrever** `SKILL.md` com o procedimento acima.
- [ ] **Passo 2: rodar** `sh .agents/bin/bmax run -- bash tests/sa_structure_test.sh`. Devem passar a
  descrição dentro do limite, as linhas dentro do limite e os caminhos referenciados existentes.
- [ ] **Passo 3: commit** (condicional).

---

### Task 8: Consumidores, evals e versão

**Arquivos:**
- Modificar:
  - `plugins/solutions-architect/skills/architect/references/workflow.md` (linha da etapa 3);
  - `plugins/solutions-architect/skills/review/references/method-checks.md` (checks 4 e 6);
  - `plugins/solutions-architect/agents/architecture-reviewer.md`;
  - `plugins/solutions-architect/skills/docs/SKILL.md`;
  - `plugins/solutions-architect/skills/docs/assets/sad-arc42-lite.md`;
  - `plugins/solutions-architect/README.md` (linha da skill `diagram`);
  - `plugins/solutions-architect/.claude-plugin/plugin.json` (`version` para `0.4.0`).
- Modificar (graders de arquivo; mudança intencional do nome do arquivo de saída):
  - `evals/drawio-four-views/graders/file-{topology,network,dataflow-security,dr}.md`: `path` para
    `architecture/diagrams/architecture.drawio`;
  - `evals/drawio-four-views/graders/network-content.md`: `focus` para o mesmo arquivo e texto "the
    `network` page of the draw.io XML shows...";
  - `evals/drawio-k8s-third-party/graders/shapes.md`: `focus` para o mesmo arquivo.

  Os graders de regex, os prompts e as fixtures das evals não mudam.
- Modificar: `tests/sa_structure_test.sh`

**Interfaces:**
- Produz a frase exata de detecção, igual nos 5 arquivos (`skills/diagram/SKILL.md`, `workflow.md`,
  `skills/docs/SKILL.md`, `method-checks.md` e `architecture-reviewer.md`):
  `If diagrams/architecture.drawio exists it is the diagram; otherwise the per-view files (topology.drawio, network.drawio, dataflow-security.drawio, dr.drawio) are.`
- Produz a etapa 3 do workflow: as saídas passam a ser `diagrams/architecture.drawio` (as páginas
  exigidas pelo manifest) e `diagrams/*.mmd`. O gate é o validador em modo multipágina com
  `--manifest`; num workspace legado, os 4 arquivos como hoje.
- Produz o template SAD com `diagrams/architecture.overview.svg`, `architecture.network.svg` e
  `architecture.dr.svg`, mais uma nota para workspace legado (`<view>.drawio.svg`).

- [ ] **Passo 1: teste que falha** em `sa_structure_test.sh`: `grep -F` da frase nos 5 arquivos (Foco
  5).
- [ ] **Passo 2: rodar e ver falhar.**
- [ ] **Passo 3: editar** os arquivos listados.
- [ ] **Passo 4: rodar** `sa_structure_test.sh` e `sa_diagram_test.sh`, e conferir que cada grader
  editado continua com frontmatter YAML válido (`type`, `path` ou `focus`).
- [ ] **Passo 5: commit** (condicional).

---

### Task 9: ADR-0004 (sessão principal com o humano)

**Arquivos:**
- Criar: `docs/adr/0004-diagram-single-file-conditional-pages.md`. É protegido: a sessão principal
  propõe o texto e o humano confirma ou escreve.

**Interfaces:**
- Produz a ADR no formato das ADRs 0001–0003:
  - Contexto: D8; os fatos F6 e F9 da spec.
  - Decisão: §4, abordagem B.
  - Consequências: os dois modos do validador; a regra de detecção; workspaces da v0.3 continuam
    válidos; graders de arquivo das evals atualizados.
  - Status `accepted` só depois da confirmação do humano.

- [ ] **Passo 1:** mostrar o rascunho ao humano e pedir confirmação.
- [ ] **Passo 2:** gravar a versão confirmada.

---

### Task 10: Aceite ponta a ponta e gates

**Arquivos:** nenhum no repositório. O workspace de teste fica no scratchpad.

- [ ] **Passo 1:** copiar `plugins/solutions-architect/evals/_fixtures/workspace/architecture` para um
  diretório temporário. Gerar `architecture.drawio` seguindo o `SKILL.md` novo, sem `claude -p`.
- [ ] **Passo 2:** validar com `--library` e `--manifest`. O esperado é a linha 1 `pass` e nenhuma
  linha `warn:`.
- [ ] **Passo 3:** exportar o PNG da página `overview` e da `network` e conferir na imagem:
  - Fargate laranja e Aurora magenta, com glifo branco;
  - rótulos de grupo legíveis;
  - conectores sem rótulo sobreposto;
  - legenda e rodapé presentes.

  Registrar o resultado no relatório.
- [ ] **Passo 4:** abrir o arquivo no draw.io e conferir à mão:
  - os toggles da legenda escondem e mostram camada e tag;
  - os cliques na VPC e na Region abrem as páginas;
  - os tooltips mostram dono, SLA e runbook.
- [ ] **Passo 5:** `sh .agents/bin/bmax gate fast`, depois `sh .agents/bin/bmax gate slow` e
  `make validate`. Tudo verde.
- [ ] **Passo 6:** evals `drawio-four-views`, `drawio-k8s-third-party` e `diagram-trigger` só com
  aprovação de custo do usuário. Antes, rode `evals/_harness/run.py ... --estimate`.
- [ ] **Passo 7:** fechamento (`AGENTS.md`):
  - perguntar sobre a revisão independente (`docs/review.md`);
  - apagar `.agents/plans/sa-diagram-style.md`;
  - acrescentar uma linha em `.agents/progress.md`;
  - propor lições: o hook D13 bloqueia leituras quando um caminho terminado em `/aws` é seguido de
    espaço, e a allowlist antiga perdia nomes concatenados.

## Execução

Decidido pelo usuário em 2026-12-03:

- Modo: um único subagente Sonnet executa as Tasks 1–8 e os passos 1–5 da Task 10. A Task 9, os
  passos 6–7 da Task 10 e a validação final ficam com a sessão principal.
- Ambiente: worktree `.claude/worktrees/sa-diagram-style`, branch `feat/sa-diagram-style`.
- Commits: um commit convencional por tarefa, sem push e sem `--no-verify`, com as linhas de autoria
  da sessão. Os passos "commit (condicional)" valem como "commit".
- Execuções pagas: só o `--estimate`; rodar depende de aprovação do usuário.
- Se surgir dúvida ou problema que mude o que a spec pede, pare e relate antes de seguir.
