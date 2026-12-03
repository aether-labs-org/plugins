# solutions-architect — padrão de estilo dos diagramas AWS (design)

**Data:** 2026-12-03
**Status:** proposto; aprovado em conversa nos pontos marcados "decisão do usuário"
**Substitui:** a D8 de `docs/plans/2026-09-22-solutions-architect-plan.md` (por meio da ADR-0004, §5.12)
**Versão-alvo do plugin:** 0.4.0

---

## 1. Por quê

O usuário pediu que a skill `diagram` do plugin `solutions-architect` produza diagramas AWS num padrão
de estilo definido por um checklist (§1.1). Uma auditoria de 2026-12-03 comparou a skill com o
checklist e gerou uma visão de teste a partir da fixture `evals/_fixtures/workspace` (§1.2).

### 1.1 Checklist do usuário

- **Ícones:** oficiais AWS (biblioteca aws4 / 2026), cores por categoria sem alteração, label abaixo do
  ícone, nenhum nome de ícone inventado (conferido na biblioteca).
- **Hierarquia:** AWS Cloud > Region > VPC > AZ > subnet (pública/privada), com os estilos de grupo
  oficiais; serviços globais fora da Region.
- **Conectores:** ortogonais, `jumpStyle=gap`, fluxo da esquerda para a direita, setas numeradas na ordem
  do fluxo, `flowAnimation` só no caminho principal, tracejado para acesso a dados.
- **Texto:** Helvetica 12 (11 nos conectores), cor `#232F3E`, contraste legível.
- **Legenda** obrigatória e **rodapé** com dono, sistema, data, versão e fonte da verdade (repo/IaC).
- **Interatividade:** tooltips nos serviços (dono, SLA, runbook); camadas Arquitetura, Fluxo, Segurança
  e Legenda; tags com links de toggle (`data:action/json`); drill-down entre páginas (`data:page/id`).
- **Saída:** `.drawio` editável, nunca só PNG/SVG.

### 1.2 Fatos da auditoria

| # | Fato | Evidência |
|---|---|---|
| F1 | A allowlist AWS4 tem 516 nomes, gerada do draw.io 31.3.2 por `grep` de literais; os palettes AWS4 do draw.io 32.7.4 instalado definem 914 nomes. Faltam 477, entre eles `bedrock`, `group_vpc2`, `group_account`, `app_runner`, `elasticache_for_valkey`, `gateway_load_balancer`. | `providers/aws/aws4-allowlist.txt`; palettes `Sidebar.prototype.addAWS4*Palette` em `app.min.js` do draw.io 32.7.4 |
| F2 | `aws4-shapes.md` usa dois nomes que saíram dos palettes atuais (`cloudwatch` → `cloudwatch_2`, `group_vpc` → `group_vpc2`) e manda desenhar Bedrock com `machine_learning`, mas `bedrock` existe. | idem |
| F3 | A tabela de serviços não traz `fillColor`/`strokeColor`; o único exemplo completo é o ALB (roxo, `strokeColor=none`). Seguindo a skill ao pé da letra, Fargate e Aurora saíram roxos e com o glifo escuro. Nos palettes, o ícone de serviço usa a cor da categoria e `strokeColor=#ffffff`. | PNG exportado da visão de teste; palettes do draw.io |
| F4 | `validate_drawio.py` aprovou um arquivo com id duplicado, `target` inexistente e `parent` inexistente. As 5 fixtures atuais passam numa checagem estrutural. | teste negativo em 2026-12-03 |
| F5 | O validador só lê a primeira página (`root.find("diagram")`). | `scripts/validate_drawio.py:29` |
| F6 | A visão `network` exige um contêiner VPC (`validate_drawio.py:120`); um design sem VPC (API Gateway + Lambda + DynamoDB) não passa no gate sem inventar uma VPC. | código |
| F7 | Os rótulos oficiais dos grupos não atingem 4,5:1 (WCAG AA) sobre o fundo: VPC `#AAB7B8` 2,06:1; Region/AZ `#147EBA` 4,45:1; subnet pública `#248814` 4,15:1; subnet privada `#147EBA` 4,00:1. `#232F3E` dá 12–13:1. | cálculo de contraste |
| F8 | Nenhum padrão hoje para `fontFamily`, fonte 11 nos conectores, `jumpStyle`, `flowAnimation`, tracejado, legenda, rodapé, tooltips, camadas, tags, links ou serviços globais. | `SKILL.md`, `references/` |
| F9 | A D8 (4 visões obrigatórias, 1 arquivo cada) foi decidida sem justificativa registrada. Os 4 assuntos são os certos para AWS, mas a forma fixa duplica componentes em 3–4 arquivos, contradiz a escolha de visões por preocupação (ISO/IEC/IEEE 42010, C4, arc42) e impede drill-down entre visões. | `docs/plans/2026-09-22-solutions-architect-plan.md` §2 e §6.1 |
| F10 | O manifest não tem dono, sistema, versão, SLA nem runbook; tem `iac_path`, e `tagging.required` já exige a tag `Owner`. | `evals/_fixtures/workspace/architecture/manifest.json` |
| F11 | O draw.io 32.7.4 aceita `data:action/json,{"actions":[{"toggle":{...}}]}` com os seletores `cells`, `tags` (+ `tagsMatch`), `layers` e `excludeCells`; guarda tags no atributo `tags` separado por espaço; lê `tooltip` e aplica placeholders quando `placeholders="1"`; reconhece `data:page/id,<id>`. | `Graph.prototype.getCellsForAction`, `getTagsForCell`, `convertValueToTooltip`, `Graph.isPageLink` em `app.min.js` |

## 2. Objetivos, não objetivos, antiobjetivos

**Objetivos**

1. Todo diagrama que a skill gera atende ao checklist (§1.1), com os desvios decididos em §4.
2. A D8 passa a ser: um arquivo, visões condicionais ao design, drill-down entre páginas.
3. O validador pega erros estruturais em todas as páginas.
4. O estilo fica num único arquivo de referência.

**Não objetivos:** C4 em Mermaid (`context.mmd`, `container.mmd` ficam como estão); layout automático;
outros provedores; hierarquia multiconta (AWS Cloud > Account > Region), que fica "a confirmar";
navegação entre arquivos.

**Antiobjetivos** (seria falha mesmo funcionando):

- inventar nome de ícone, infraestrutura (uma VPC para passar no gate) ou dado (dono, SLA, runbook);
- reprovar no gate um workspace já aprovado por causa de regra de estilo;
- quebrar workspaces da v0.3 com os 4 arquivos;
- repetir o padrão de estilo em vários arquivos.

## 3. Restrições

- `AGENTS.md`: ADRs e os guias do `bmax.yml` são protegidos (o humano confirma a edição); um plugin não
  referencia outro; nunca editar expectativa de teste, baseline ou limite para passar num gate.
- Scripts em Python stdlib; o `allowed-tools` da skill só libera os scripts que ela chama.
- Linha 1 da saída dos scripts segue o contrato de sensor (`id<TAB>classe<TAB>status<TAB>resumo`).
- O draw.io em snap só lê e grava abaixo de `$HOME` (o `export_drawio.sh` já trata).
- O hook D13 do plugin bloqueia comandos Bash em que `aws` aparece como palavra seguida de espaço (ex.:
  um caminho terminado em `/aws` seguido de outro argumento). Os comandos documentados não podem cair
  nesse padrão.
- Artefatos no idioma do manifest (`language`, D12); código e `SKILL.md` em inglês.

## 4. Abordagens

**D8 (decisão do usuário: consolidar e tornar condicional).**

| Abordagem | Troca |
|---|---|
| A. Manter 4 arquivos, mas condicionais | Pouca mudança; corrige F6. Camadas Fluxo/Segurança repetiriam a visão `dataflow-security`; drill-down só dentro de cada arquivo. |
| **B. Um arquivo, páginas condicionais (escolhida)** | Uma página de visão geral com camadas substitui topology + dataflow-security; Rede e DR viram páginas com drill-down. Sem duplicação e alinhada ao checklist. Muda validador, gate, review, docs, evals e testes. |
| C. Manter a D8 | Nada muda além do estilo; F6 e a duplicação continuam. |

**Outras decisões do usuário**

- Rótulos de grupo em `#232F3E`; borda, fundo e ícone continuam os oficiais (F7).
- Validador: estrutura reprova; estilo só avisa, com a linha 1 em `pass`.
- Dados de tooltip e rodapé: campos opcionais no manifest; a skill pergunta o que faltar.

- Pedido de parte das páginas: a skill sugere, pergunta e segue a decisão do usuário (§5.1).
- Workspace da v0.3: continua no formato antigo e a skill oferece migrar (§5.1).

**Chamadas do agente** (o usuário pode corrigir):

- página de visão geral com id `overview`; estilo em `skills/diagram/references/style.md`;
- allowlist = nomes atuais ∪ nomes antigos, com aviso para os antigos;
- rótulo de conector com fundo branco; na Rede, AZs em linhas e níveis em colunas;
- workspaces antigos aceitos pelo validador e pelo gate;
- sem como perguntar, a skill não trava: "a confirmar" para dados e o pedido vale como decisão de
  páginas; "a confirmar" conta como preenchido no aviso;
- a saída do validador mantém os ids por visão de hoje (`diagram-topology`...), para não editar
  graders de regex;
- componente numa página de detalhe conta para a regra de topology;
- ids de tag fixos em inglês, texto da legenda traduzido.

## 5. Design

### 5.1 Arquivo e páginas

A skill grava `architecture/diagrams/architecture.drawio`, XML sem compressão, com estas páginas
(`<diagram id=... name=...>`):

| Página | `id` | Nome (pt-BR / en) | Quando existe | Cobre as visões do manifest |
|---|---|---|---|---|
| Visão geral | `overview` | Visão geral / Overview | sempre | `topology`, `dataflow-security` |
| Rede | `network` | Rede / Network | algum componente lista `network` em `diagrams` | `network` |
| DR | `dr` | DR / DR | algum componente lista `dr` em `diagrams` | `dr` |
| Detalhe | `detail-<id do contêiner>` | livre | opcional, quando um contêiner (ex.: cluster EKS) tem detalhe que poluiria a visão geral | — |

O vocabulário `diagrams` do manifest (`topology`, `network`, `dataflow-security`, `dr`) não muda. A
skill `design` continua decidindo em que visões cada componente aparece; com isso decide quais páginas
existem. A regra "DR só sai se os requisitos dizem que não há DR" passa a ser: a página `dr` existe
quando algum componente lista `dr`; se `requirements.md` registra RTO/RPO com região secundária e
nenhum componente lista `dr`, o validador avisa.

**Pedido de parte das páginas (decisão do usuário).** Quando o pedido cobre menos páginas do que o
manifest exige ("desenhe só a topologia"), a skill diz quais páginas o manifest exige, pergunta quais
desenhar e segue a resposta. Grava só as páginas escolhidas, sem tocar nas demais páginas que já
existam no arquivo, valida só essas (`--pages`, §5.10) e termina dizendo quais páginas ainda faltam para
o gate da etapa 3. Sem como perguntar (o ambiente não oferece a pergunta, ou o pedido diz para não
perguntar), o pedido vale como a decisão. Dentro do workflow do `architect`, todas as páginas exigidas
continuam obrigatórias no gate.

**Workspace da v0.3 (decisão do usuário).** Regra única de detecção, usada pela skill, pelo gate, pelo
`docs`, pelo `review` e pelo `architecture-reviewer`: se `diagrams/architecture.drawio` existe, ele
vale; senão, valem os arquivos por visão (`topology.drawio`, `network.drawio`,
`dataflow-security.drawio`, `dr.drawio`). Num workspace só com os arquivos antigos, a skill continua
editando-os no formato antigo (modo legado do validador) e oferece a migração uma vez. Aceita a
migração, ela gera `architecture.drawio`, valida, atualiza os links do `docs` e só apaga os arquivos
antigos e seus exports com confirmação explícita. Sem como perguntar, não migra.

### 5.2 Camadas (todas as páginas)

| Camada | id | Conteúdo |
|---|---|---|
| Arquitetura / Architecture | `1` (camada padrão, com `value` = nome) | contêineres (AWS Cloud, Region, VPC, AZ, subnets, cluster) e ícones |
| Fluxo / Flow | `layer-flow` | todos os conectores |
| Segurança / Security | `layer-security` | fronteiras de confiança (sobreposições `container=0`, `sa_kind="trust-boundary"`), marcas de dado classificado |
| Legenda / Legend | `layer-legend` | legenda (`sa_kind="legend"`) e rodapé (`sa_kind="footer"`) |

Camadas no draw.io só agrupam células de primeiro nível: um ícone dentro de uma subnet fica na camada
da subnet. Por isso a fronteira de confiança deixa de ser contêiner e vira sobreposição; o validador já
só exige que ela exista. Uma camada pode ficar vazia numa página (ex.: Segurança na página DR).

### 5.3 Página Visão geral

- Fora da AWS Cloud, à esquerda: usuários, internet, SaaS e sistemas externos.
- AWS Cloud (`sa_kind="account"`, estilo oficial `group_aws_cloud_alt`) > Region > VPC > componentes.
  AZs e subnets ficam na página Rede.
- Serviços globais dentro da AWS Cloud e fora da Region: CloudFront, Route 53, IAM, IAM Identity
  Center, Organizations, Shield, Global Accelerator, WAF quando associado ao CloudFront.
- Fluxo da esquerda para a direita: origem → borda/global → entrada → computação → dados.
- Todo conector da camada Fluxo começa pelo número do passo (`1 HTTPS (TLS 1.2+)`); acesso a dados
  também é numerado.
- O caminho principal leva a tag `main-path` e `flowAnimation=1`; acesso a dados leva a tag
  `data-access` e `dashed=1`.
- Pelo menos uma fronteira de confiança; onde há dado pessoal, o componente leva a tag `personal-data`
  e o rótulo diz o que é ("Aurora — pedidos, dados pessoais").
- Drill-down: a VPC leva `link="data:page/id,network"`; a Region primária leva `link="data:page/id,dr"`;
  um contêiner com página de detalhe leva `link="data:page/id,detail-<id>"`. Toda página que não é a
  visão geral tem um link de volta para `overview`.

### 5.4 Página Rede

AWS Cloud > Region > VPC (com `cidr`) > AZ > subnets (com `cidr`). Cada AZ é uma linha; os níveis
pública | privada-app | privada-dados são colunas, para o fluxo correr da esquerda para a direita.
Internet gateway na borda esquerda da VPC, NAT por AZ na subnet pública, endpoints e links entre redes
(TGW, peering, VPN) visíveis. Regras de contenção e CIDR de hoje continuam (erros).

### 5.5 Página DR

Região primária e secundária (`role="primary|secondary"`), replicação com intervalo, sentido do
failover e rótulos de RTO/RPO. Regra de hoje continua (erro).

### 5.6 Estilo (`skills/diagram/references/style.md`, fonte única)

Todos os valores abaixo vêm dos palettes do draw.io 32.7.4, salvo os desvios marcados.

- **Texto:** todo vértice com `fontFamily=Helvetica;fontSize=12;fontColor=#232F3E`; todo conector com
  `fontFamily=Helvetica;fontSize=11;fontColor=#232F3E;labelBackgroundColor=#FFFFFF`.
- **Grupos:** estilos oficiais (AWS Cloud, Region, VPC = `group_vpc2`, AZ, subnet pública e privada),
  com `fontColor=#232F3E` no lugar da cor oficial do rótulo (desvio decidido, F7).
- **Ícones:** label abaixo (`verticalLabelPosition=bottom;verticalAlign=top;align=center`).
  Ícone de serviço (`shape=mxgraph.aws4.resourceIcon;resIcon=...`): `fillColor` da categoria e
  `strokeColor=#ffffff`. Ícone de recurso (`shape=mxgraph.aws4.<nome>`): `fillColor` da categoria e
  `strokeColor=none`. Cores por categoria:

  | Categoria | Cor |
  |---|---|
  | Compute, Containers | `#ED7100` |
  | Storage | `#7AA116` |
  | Database, Developer Tools | `#C925D1` |
  | Networking & Content Delivery, Analytics | `#8C4FFF` |
  | Application Integration, Management & Governance | `#E7157B` |
  | Security, Identity & Compliance | `#DD344C` |
  | Artificial Intelligence / Machine Learning | `#01A88D` |
  | General resources (Users, Client...) | `#232F3D` |

  A cor de cada nome vem do arquivo gerado em §5.9; a tabela é o resumo para quem lê.
- **Conectores:** `edgeStyle=orthogonalEdgeStyle;jumpStyle=gap;html=1;endArrow=block;endFill=1`;
  saída à direita, entrada à esquerda quando o layout permite; caminho principal com `flowAnimation=1`;
  acesso a dados com `dashed=1`.
- **Legenda** (camada Legenda, uma por página): tipos de conector (principal animado, acesso a dados
  tracejado, demais), significado dos números, tipos de grupo usados, marca de dado pessoal e os links
  de toggle (§5.7).
- **Rodapé** (camada Legenda, um por página): `Sistema: <system> · Dono: <owner> · Versão: <version> ·
  Gerado em: <AAAA-MM-DD> · Fonte da verdade: <repo>/<iac_path>`; campo ausente vira "a confirmar".
- **Tooltips:** todo componente leva os atributos `owner`, `sla` e `runbook` (valor ou "a confirmar"),
  `placeholders="1"` e `tooltip="Dono: %owner%<br>SLA: %sla%<br>Runbook: %runbook%"` no idioma do
  manifest.
- **Tags:** atributo `tags`, ids fixos em inglês (como os ids de camada), minúsculas com hífen,
  separados por espaço: `main-path`, `data-access`, `personal-data`, `global`, `external`. O texto que
  os descreve na legenda segue o idioma do manifest. Conector com tag usa o invólucro `<object>`.
- **Idioma:** nomes de páginas, camadas, legenda, rodapé e tooltip seguem `manifest.language`; ids de
  página, camada e tag não mudam.

### 5.7 Links de toggle e de página

Na legenda, um item por camada e por tag usada, com `link` no formato (XML com `&quot;`):

```
data:action/json,{"actions":[{"toggle":{"layers":["layer-flow"]}}]}
data:action/json,{"actions":[{"toggle":{"tags":["personal-data"]}}]}
```

Página: `data:page/id,<id da página>`. Links funcionam no editor (clique pelo tooltip), no lightbox e na
apresentação; num SVG exportado de uma página só, o link de página não navega (aceito).

### 5.8 Manifest: campos opcionais

| Onde | Campo | Tipo |
|---|---|---|
| topo | `system`, `owner`, `repo`, `version` | string não vazia |
| `components[]` | `owner`, `sla`, `runbook` | string não vazia |

`validate_manifest.py` aceita os campos e reprova só tipo errado; manifests antigos continuam válidos.
Antes de desenhar, a skill lista os campos ausentes e faz uma rodada de perguntas pela interface (uma
pergunta por campo do topo e uma por componente sem dono/SLA/runbook, até 4 por rodada). Para o SLA, ela
sugere o `measure` dos NFRs que o ADR do componente atende. O que o humano informar vai para o
manifest; "não sei" deixa o campo ausente, e o diagrama mostra "a confirmar".

Sem como perguntar (o ambiente não oferece a pergunta, ou o pedido diz para não perguntar), a skill não
trava: escreve "a confirmar" e lista os campos pendentes na mensagem final. No diagrama, o atributo com
"a confirmar" conta como preenchido (não gera aviso); o aviso é para atributo ausente.

### 5.9 Biblioteca AWS4 (allowlist e cores)

- Novo gerador `providers/aws/scripts/build_aws4_library.py <app.asar>` (stdlib): lê os palettes
  `Sidebar.prototype.addAWS4*Palette` (sem os `AWS4b`, tolerando espaço e quebra de linha) e escreve:
  - `providers/aws/aws4-allowlist.txt`: nomes atuais ∪ nomes já presentes (formato de hoje, um por linha);
  - `providers/aws/aws4-library.tsv`: `nome<TAB>fillColor<TAB>palette` só dos nomes atuais. O
    palette `Retired` (ícones de serviços aposentados) vai só para a allowlist, então esses ícones
    avisam como nome antigo (decisão na validação final).
- `providers/aws/README.md` documenta a geração e registra a versão do draw.io (32.7.4), como já faz
  `providers/kubernetes/README.md`.
- Nome presente na allowlist e ausente do TSV = antigo: o validador avisa e sugere o atual quando há
  um com o mesmo prefixo (`cloudwatch` → `cloudwatch_2`, `group_vpc` → `group_vpc2`).

### 5.10 Validador

- **Modo multipágina** (sem `--view`): valida todas as páginas de `architecture.drawio`, ou só as de
  `--pages overview,network,...`. `overview` recebe as regras de hoje de topology e dataflow-security;
  `network`, as de network; `dr`, as de dr; `detail-*`, só as comuns. Para a regra de topology, um
  componente desenhado numa página `detail-*` conta como presente.
- **Modo legado** (`--view`): as regras de hoje, para arquivos de uma página, mais os erros
  estruturais abaixo (decisão na validação final: a skill ainda edita esses arquivos), sem avisos de
  estilo (decisão da revisão: não empurrar a reestilização de arquivos antigos). Os testes atuais
  não mudam.
- **Erros novos** (reprovam): id duplicado na página; `parent`, `source` ou `target` inexistente; link
  `data:page/id` para página que o arquivo não tem (também com `--pages`); com `--manifest`, página
  exigida (§5.1) ausente, considerando
  só as páginas de `--pages` quando a opção é usada.
- **Avisos** (linha 1 continua `pass`, resumo com "N style warning(s)", até 15 linhas `warn:`):
  fonte, tamanho e cor do texto; conector sem `orthogonalEdgeStyle`, `jumpStyle=gap` ou fonte 11;
  `flowAnimation` fora de `main-path`; `data-access` sem `dashed=1`; cor do ícone diferente da
  categoria (`--library`); ícone de serviço sem `strokeColor=#ffffff`; label fora de baixo; rótulo de
  grupo fora de `#232F3E`; Region fora da AWS Cloud; serviço global dentro de Region; legenda, rodapé
  ou alguma das 4 camadas ausente; componente sem `owner`/`sla`/`runbook`; nome de ícone antigo.
- **Saída:** linha 1 `diagram<TAB>correctness<TAB>pass|fail<TAB>...` para o arquivo; depois uma linha
  por visão do manifest coberta, no mesmo formato e com os ids de hoje: a página `overview` gera
  `diagram-topology` e `diagram-dataflow-security`; `network` gera `diagram-network`; `dr` gera
  `diagram-dr`; `detail-*` gera `diagram-detail-<id>`. Assim os graders de regex das evals
  (`drawio-four-views`, `greenfield-web-3tier`) continuam valendo sem edição.
- Nova opção `--library <aws4-library.tsv>`; sem ela, os avisos de cor e de nome antigo não rodam.

### 5.11 Export

`export_drawio.sh <arquivo> [fmt]` passa a exportar cada página para `<arquivo sem .drawio>.<id da
página>.<fmt>` (ex.: `architecture.overview.svg`), com o XML embutido. Uma página só com id
`overview`, `network`, `dr` ou `detail-*` também sai por id; um arquivo de uma página sem esses ids
(formato antigo) continua gerando `<arquivo>.<fmt>` como hoje (decisão da revisão). O teste de `skip` sem draw.io continua.

### 5.12 Consumidores e registro

| Arquivo | Mudança |
|---|---|
| `docs/adr/0004-...md` (protegido) | ADR que substitui a D8; o usuário confirma o texto |
| `skills/diagram/SKILL.md` | procedimento novo (ler `style.md`, perguntar campos ausentes, gravar `architecture.drawio`, validar em modo multipágina com `--library`, exportar por página, atualizar `diagrams` no manifest); descrição atualizada mantendo os termos que o eval `diagram-trigger` cobre |
| `skills/diagram/references/views.md` | contrato das páginas (neutro de provedor) |
| `skills/diagram/references/aws/aws4-shapes.md` | padrões corrigidos (`group_vpc2`, `cloudwatch_2`, `bedrock`, cores, `strokeColor`, AWS Cloud completo, serviços globais); remete a `style.md` para texto e conectores |
| `skills/diagram/references/kubernetes-shapes.md`, `third-party-icons.md` | remetem a `style.md`; padrões com a fonte e a cor de texto |
| `skills/diagram/references/style.md` | novo, fonte única (§5.6, §5.7) |
| `skills/architect/references/workflow.md` | etapa 3: `diagrams/architecture.drawio` com as páginas exigidas; gate em modo multipágina; workspaces com 4 arquivos continuam aceitos |
| `skills/review/references/method-checks.md`, `agents/architecture-reviewer.md` | evidência nas páginas `dr` e `network` (ou nos arquivos antigos) |
| `skills/docs/SKILL.md`, `skills/docs/assets/sad-arc42-lite.md` | imagens das páginas exportadas |
| `scripts/validate_drawio.py`, `scripts/validate_manifest.py`, `scripts/export_drawio.sh` | §5.10, §5.8, §5.11 |
| `providers/aws/...` | §5.9 |
| `evals/drawio-four-views`, `evals/drawio-k8s-third-party` | só os graders que apontam para arquivo mudam (`file-*.md`, o `focus` de `network-content.md` e de `shapes.md`) para `architecture.drawio`; é mudança intencional do nome do arquivo de saída, não ajuste para passar. Os graders de regex (`valid-*`, `view-*` de `greenfield-web-3tier`) não mudam. Prompts e fixtures compartilhadas não mudam |
| `tests/sa_diagram_test.sh`, `tests/fixtures/sa/diagram/` | testes novos (§6) sem mudar os existentes |
| `README.md` do plugin, `.claude-plugin/plugin.json` | descrição da skill; versão 0.4.0 |

## 6. Aceite

1. Uma fixture nova `tests/fixtures/sa/diagram/architecture.drawio` (overview + network + dr, camadas,
   legenda, rodapé, tooltips, tags, links) passa com 0 erros e 0 avisos.
2. Testes negativos reprovam: id duplicado, `target` inexistente, `parent` inexistente, link para
   página inexistente, página exigida ausente.
3. Testes de aviso: cor de categoria errada, nome antigo (`cloudwatch`), serviço global dentro de
   Region, conector sem `jumpStyle` — linha 1 `pass` e o aviso listado.
4. Um manifest sem nenhum componente em `network` passa sem página Rede e sem VPC.
4a. `--pages overview` valida só a visão geral, mesmo com o manifest exigindo `network` e `dr`.
4b. Os 4 arquivos de fixture atuais continuam passando no modo legado; a regra de detecção (§5.1)
    está escrita igual em `SKILL.md`, `workflow.md`, `docs`, `method-checks.md` e no
    `architecture-reviewer`.
5. Todos os testes atuais de `tests/sa_diagram_test.sh` e `tests/sa_structure_test.sh` passam sem
   alteração de expectativa.
6. Todo `mxgraph.aws4.*` citado nas skills está na allowlist regerada; `bedrock`, `group_vpc2` e
   `cloudwatch_2` estão nela.
7. A partir da fixture `evals/_fixtures/workspace`, uma geração seguindo a skill nova produz
   `architecture.drawio` com 0 erros e 0 avisos, e o PNG exportado mostra cores de categoria, glifo
   branco, rótulos legíveis, legenda e rodapé (conferência visual registrada).
8. Gates `fast` e `slow` verdes; `make validate` verde.
9. Evals `drawio-four-views`, `drawio-k8s-third-party` e `diagram-trigger` rodadas só com aprovação de
   custo do usuário.

## 7. Deixado ao construtor

Coordenadas e desenho exato da legenda; texto dos avisos; regex do gerador; detalhes do loop de export;
lista final de serviços globais além dos de §5.3; redação do `SKILL.md` dentro do procedimento de §5.12.

## 8. A confirmar

- Se a biblioteca AWS4 do draw.io 32.7.4 corresponde ao release 2026 dos AWS Architecture Icons.
- Hierarquia multiconta (AWS Cloud > Account > Region com `group_account`).
- Se `flowAnimation` aparece animado no SVG que o `docs` embute.
- Base do índice de página do `drawio -x -p` (0 ou 1) na CLI instalada.
- O plano `.agents/plans/sa-v0.3-discovery.md` continua `active` com o mesmo escopo; confirmar se foi
  concluído antes de começar.
