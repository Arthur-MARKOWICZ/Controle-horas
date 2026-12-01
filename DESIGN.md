---
name: Controle de horas
description: Painel de ponto para gestores — estrutura de cartão de ponto, horários lidos como quadro de partidas, cobalto como identidade.
colors:
  # Tema claro: Cobalto (data-theme="light")
  ground: "#f5f6f8"
  surface: "#ffffff"
  ink: "#0b1a3a"
  muted: "#56617a"
  line: "#dfe3ea"
  line-strong: "#0033a0"
  cobalt: "#0033a0"
  cobalt-deep: "#00287d"
  cobalt-seam: "#001b57"
  cobalt-edge: "#2a52b3"
  cobalt-label: "#b8c8ef"
  on-cobalt: "#ffffff"
  side: "#ffffff"
  side-ink: "#0b1a3a"
  side-muted: "#45516b"
  side-edge: "#d5d9e2"
  late: "#d0342c"
  board-negative: "#ffb0a3"
  board-positive: "#b6f0c4"
  # Tema escuro 1: Cobalto noturno (data-theme="dark")
  night-ground: "#0b1328"
  night-side: "#070d1d"
  night-surface: "#111b35"
  night-ink: "#e6ecfa"
  night-muted: "#93a0bf"
  night-line: "#1f2b4a"
  night-line-strong: "#3a4a72"
  night-side-on: "#16264f"
  night-primary: "#8fb0ff"
  night-on-primary: "#0b1328"
  night-late: "#ff8a7a"
  # Tema escuro 2: Grafite (data-theme="graphite")
  graphite-ground: "#16181c"
  graphite-side: "#101215"
  graphite-surface: "#1e2126"
  graphite-ink: "#e8e9ec"
  graphite-muted: "#9a9ea7"
  graphite-line: "#2d3138"
  graphite-line-strong: "#4a505a"
  graphite-side-on: "#1d2a4d"
  graphite-primary: "#3560f0"
  graphite-on-primary: "#ffffff"
  graphite-link: "#8fb0ff"
  graphite-board: "#1d2a4d"
  graphite-board-edge: "#2c3b66"
  graphite-board-label: "#aab8dc"
  graphite-tile: "#0f1a3a"
  graphite-tile-ink: "#dbe5ff"
  graphite-tile-seam: "#070d22"
  graphite-late: "#ff7b66"
  graphite-board-negative: "#ff8a7a"
  graphite-board-positive: "#8fdc9f"
typography:
  page-title:
    fontFamily: "Libre Franklin, system-ui, sans-serif"
    fontSize: "1.625rem"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  section-title:
    fontFamily: "Libre Franklin, system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 700
    lineHeight: 1.3
  body:
    fontFamily: "Libre Franklin, system-ui, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "Libre Franklin, system-ui, sans-serif"
    fontSize: "0.6875rem"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "0.1em"
  time-flap:
    fontFamily: "Overpass Mono, ui-monospace, monospace"
    fontSize: "1.625rem"
    fontWeight: 700
    lineHeight: 1.45
  time-table:
    fontFamily: "Overpass Mono, ui-monospace, monospace"
    fontSize: "1rem"
    fontWeight: 700
    lineHeight: 1.4
rounded:
  tile: "3px"
  control: "6px"
  panel: "8px"
spacing:
  xs: "4px"
  sm: "8px"
  md: "16px"
  lg: "24px"
  xl: "32px"
  2xl: "48px"
components:
  button-primary:
    backgroundColor: "{colors.cobalt}"
    textColor: "{colors.on-cobalt}"
    rounded: "{rounded.control}"
    height: "44px"
    padding: "0 26px"
  button-primary-hover:
    backgroundColor: "{colors.cobalt-deep}"
  button-secondary:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    height: "44px"
    padding: "0 18px"
  flap-tile:
    backgroundColor: "{colors.cobalt-deep}"
    textColor: "{colors.on-cobalt}"
    typography: "{typography.time-flap}"
    rounded: "{rounded.tile}"
    width: "24px"
  board:
    backgroundColor: "{colors.cobalt}"
    textColor: "{colors.cobalt-label}"
    rounded: "{rounded.panel}"
    padding: "16px 0"
  nav-item-active:
    backgroundColor: "{colors.cobalt}"
    textColor: "{colors.on-cobalt}"
    padding: "9px 22px"
  input:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    height: "44px"
---

# Design System: Controle de horas

## Overview

**Ideia central: o expediente lido como um cartão de ponto e um quadro de horários.** A estrutura vem do cartão de ponto (opção B aprovada): menu lateral fixo, cabeçalho do dia com as ações de ponto e o "Cartão da semana" em colunas Entrada/Saída. A forma de mostrar horários vem do quadro de partidas de rodoviária (opção A aprovada): os números do dia ficam em **plaquetas de virar** (split-flap) e todo horário é escrito em fonte mono tabular, alinhado em coluna. A identidade é o **cobalto**, azul de sinalização de metrô.

Quem usa: gestor ou admin, no computador do escritório, de dia, gerenciando equipe, ajustes, feriados e importações (ver `PRODUCT.md`). Por isso o tema padrão é claro, a densidade é de ferramenta de trabalho e os números são a interface.

O que este sistema **recusa** (o visual anterior, apontado como "cara de IA"): verde-menta, gradientes radiais no fundo, tudo dentro de card arredondado com sombra, rótulo pequeno em caixa alta acima de títulos, navegação feita de nove botões iguais.

Decisões registradas nas rodadas de aprovação:

- Estrutura: opção B "Cartão de Ponto" (sem a paleta dela).
- Horários: opção A "Painel de Partidas" (plaquetas + Overpass Mono).
- Tema claro: paleta 4 "Cobalto".
- Temas escuros: **dois**, à escolha do usuário — "Cobalto noturno" e "Grafite com cobalto".
- Referências visuais: `design/opcoes-design.html`, `design/paletas.html`, `design/paletas-dark.html`.

## Colors

Estratégia **comprometida**: o cobalto não é um detalhe, ele ocupa regiões inteiras — a faixa de plaquetas, o item ativo do menu e o botão principal. Tudo o mais é neutro levemente azulado, derivado do próprio cobalto. Vermelho existe para um único significado: **atraso ou saldo negativo**.

### Temas

O tema é guardado em `localStorage` (`theme`) e aplicado em `<html data-theme="…">`, como hoje. Passa de dois para três valores:

| `data-theme` | Nome | Quando |
|---|---|---|
| `light` | Cobalto | padrão |
| `dark` | Cobalto noturno | escuro padrão (mantém o valor `dark` atual, então quem já usa escuro cai nele) |
| `graphite` | Grafite com cobalto | escuro alternativo, mais neutro |

### Papéis (CSS custom properties)

Cada tema define o mesmo conjunto de variáveis. Os componentes só usam as variáveis, nunca hex direto.

| Variável | Cobalto (claro) | Cobalto noturno | Grafite |
|---|---|---|---|
| `--ground` (fundo da página) | `#f5f6f8` | `#0b1328` | `#16181c` |
| `--surface` (tabelas, formulários) | `#ffffff` | `#111b35` | `#1e2126` |
| `--ink` (texto) | `#0b1a3a` | `#e6ecfa` | `#e8e9ec` |
| `--muted` (texto secundário) | `#56617a` | `#93a0bf` | `#9a9ea7` |
| `--line` (divisórias) | `#dfe3ea` | `#1f2b4a` | `#2d3138` |
| `--line-strong` (borda de controle) | `#0033a0` | `#3a4a72` | `#4a505a` |
| `--side` (menu lateral) | `#ffffff` | `#070d1d` | `#101215` |
| `--side-ink` | `#0b1a3a` | `#e6ecfa` | `#e8e9ec` |
| `--side-muted` | `#45516b` | `#8d9bbd` | `#8e929b` |
| `--side-edge` | `#d5d9e2` | `#16203a` | `#23262c` |
| `--side-on` (item ativo) | `#0033a0` | `#16264f` | `#1d2a4d` |
| `--side-on-ink` | `#ffffff` | `#ffffff` | `#ffffff` |
| `--brand` (nome no menu) | `#0033a0` | `#8fb0ff` | `#8fb0ff` |
| `--primary` (botão principal, links) | `#0033a0` | `#8fb0ff` | `#3560f0` |
| `--primary-hover` | `#00287d` | `#b3caff` | `#2a4fd0` |
| `--on-primary` | `#ffffff` | `#0b1328` | `#ffffff` |
| `--link` (texto de link, "Em andamento", anel de foco) | `#0033a0` | `#8fb0ff` | `#8fb0ff` |
| `--board` (faixa de plaquetas) | `#0033a0` | `#0033a0` | `#1d2a4d` |
| `--board-edge` (divisórias da faixa) | `#2a52b3` | `#2a52b3` | `#2c3b66` |
| `--board-label` | `#b8c8ef` | `#b8c8ef` | `#aab8dc` |
| `--tile` (plaqueta) | `#00287d` | `#00287d` | `#0f1a3a` |
| `--tile-ink` (dígito) | `#ffffff` | `#ffffff` | `#dbe5ff` |
| `--tile-seam` (vinco da plaqueta) | `#001b57` | `#001b57` | `#070d22` |
| `--board-negative` (dígito negativo) | `#ffb0a3` | `#ffb0a3` | `#ff8a7a` |
| `--board-positive` (dígito positivo) | `#b6f0c4` | `#b6f0c4` | `#8fdc9f` |
| `--late` (atraso, negativo, erro) | `#d0342c` | `#ff8a7a` | `#ff7b66` |
| `--late-bg` (fundo de alerta) | `#fdecea` | `#3a1c22` | `#3a1d1b` |
| `--notice-bg` (aviso neutro/feriado) | `#e6edfb` | `#16264f` | `#1d2a4d` |
| `--success` (salvo, concluído) | `#1c7c4a` | `#8fdc9f` | `#8fdc9f` |

### Regras com nome

- **Regra do vermelho único.** Vermelho só significa atraso, saldo negativo, falta ou erro. Nunca é decoração nem cor de marca.
- **Regra do cobalto em regiões.** O cobalto aparece em área (faixa, item ativo, botão), não espalhado como detalhe em bordas e ícones.
- **Sem verde de marca.** Verde só aparece como "positivo" dentro das plaquetas e como confirmação de sucesso.
- **Regra do link legível.** Cor de texto azul (links, "Em andamento") usa `--link`, nunca `--primary`: no Grafite o `--primary` só tem contraste suficiente como fundo de botão.
- **Seleção de texto, cursor e foco** seguem o tema: `::selection` em `--primary` com `--on-primary`; `caret-color: var(--primary)`; anel de foco `2px solid var(--link)` com `outline-offset: 2px`.

## Typography

Duas famílias, carregadas do Google Fonts no `index.html` (substituindo Sora e Figtree):

- **Libre Franklin** (400, 600, 700) — toda a interface: títulos, menu, rótulos, texto.
- **Overpass Mono** (500, 700) — **todo horário e duração**: plaquetas, tabelas, campos de hora, totais. Overpass deriva da Highway Gothic, a letra das placas de estrada; é o que dá o "quadro de horários".

### Hierarquia

| Papel | Fonte | Tamanho / peso | Uso |
|---|---|---|---|
| Título da página | Libre Franklin | 1.625rem / 700, `-0.02em` | "Segunda, 30 de novembro", "Usuários" |
| Título de seção | Libre Franklin | 1rem / 700 | "Cartão da semana", "Horário padrão" |
| Texto | Libre Franklin | 0.875rem / 400, altura 1.5 | descrições, células de texto |
| Rótulo | Libre Franklin | 0.6875rem / 700, caixa alta, `0.1em` | cabeçalho de tabela, rótulo de plaqueta |
| Plaqueta | Overpass Mono | 1.625rem / 700 | números do dia |
| Horário na tabela | Overpass Mono | 1rem / 700 | entradas e saídas |
| Duração/total | Overpass Mono | 0.875rem / 500 | coluna Total, saldos em tabela |

### Regras com nome

- **Regra do horário mono.** Qualquer `HH:MM` ou `XhYY` visível usa Overpass Mono com `font-variant-numeric: tabular-nums`. Nunca em Libre Franklin.
- **Sem rótulo acima de título.** O "eyebrow" atual ("CONTROLE DE HORAS" acima de "Olá, …") sai. O título carrega o próprio peso.
- Caixa alta só em rótulo de tabela e de plaqueta.

## Layout

- **Shell:** grade de duas colunas — menu lateral de `220px` fixo à esquerda (altura total) e área de trabalho com `padding: 28px 36px`, largura máxima de conteúdo `72rem`.
- **Cabeçalho da página:** título + linha de contexto à esquerda; ações da página à direita, alinhadas pela base.
- **Faixa de plaquetas** logo abaixo do cabeçalho no Painel; nas outras páginas não aparece.
- **Ritmo:** escala de espaçamento 4/8/16/24/32/48px. Mais espaço acima de um título de seção (24–32px) do que abaixo (8–12px).
- **Responsivo:**
  - `≤ 56rem`: o menu lateral vira uma barra superior com o nome e um botão "Menu" que abre a lista de seções em painel deslizante; a área de trabalho ocupa a largura toda com `padding: 20px`.
  - Faixa de plaquetas: 5 colunas → 3 + 2 em `≤ 56rem` → 2 colunas em `≤ 42rem`, com "Saída prevista" ocupando a linha inteira em cima.
  - Ações do dia: em `≤ 42rem`, "Registrar …" ocupa a largura toda; Pausar e Almoço dividem a linha de baixo.
  - Tabelas largas (cartão da semana, histórico, usuários) rolam na horizontal dentro do próprio contêiner, com a primeira coluna fixa (`position: sticky`).

## Elevation & Depth

**Sem sombra.** A profundidade vem de cor de superfície e de borda de 1px:

- `--ground` → `--surface` com `1px solid var(--line)` para tabelas e formulários.
- Faixa de plaquetas e item ativo do menu se destacam por serem regiões de cor cheia.
- Exceções: modal e painel deslizante do menu mobile usam um véu `rgba(11, 26, 58, 0.45)` atrás e uma única sombra `0 12px 32px rgba(0, 0, 0, 0.18)`. Nada mais tem sombra.
- Nunca borda **e** sombra no mesmo elemento.

## Shapes

- Plaqueta: `3px` de raio.
- Controles (botões, campos, selects, chips de dia): `6px`.
- Painéis (tabela, formulário, faixa de plaquetas, modal): `8px`.
- Item ativo do menu: sem raio — a faixa encosta nas bordas do menu.
- Sem pílulas, exceto o seletor de tema (segmentado) e os chips de dia da semana.

## Components

### Plaqueta (componente assinatura)

Um número como `17:23` ou `−2h51` é desenhado como uma sequência de células:

- Cada **dígito** é uma plaqueta: `24px` de largura, `--tile` de fundo, `--tile-ink` de texto, Overpass Mono 700 1.625rem, raio de `3px` e um vinco horizontal de 1px no meio (`--tile-seam`).
- **Separadores** (`:`, `h`, `+`, `−`) não têm plaqueta; usam `--board-label`.
- Valor negativo pinta os dígitos com `--board-negative`; positivo (banco de horas) com `--board-positive`.
- **Movimento:** quando um valor muda (ex.: a cada minuto em jornada), só os dígitos alterados viram — duas etapas de 90ms (`steps(2)`), a metade de cima dobrando sobre o vinco. Com `prefers-reduced-motion: reduce`, a troca é instantânea.
- **Acessibilidade:** o valor completo fica num texto visualmente oculto (lido por leitores de tela e encontrável em testes) e as células individuais ficam `aria-hidden`. O rótulo da coluna ("Saída prevista") dá o contexto.
- Componente React sugerido: `components/FlapNumber/FlapNumber.tsx` recebendo a string já formatada pelos utilitários de `utils/formatTime.ts`. O cálculo continua na API.

### Faixa de plaquetas (Painel)

Região de cor `--board`, raio `8px`, `padding: 16px 0`. Cinco colunas divididas por `1px solid var(--board-edge)`: Saída prevista, Horas hoje, Tempo em pausa, Saldo do dia, Banco de horas. Cada coluna tem o rótulo (estilo rótulo, `--board-label`) e a plaqueta. Abaixo da "Saída prevista", o estado da jornada em rótulo verde (`--board-positive`): "● Em jornada", "Em pausa", "Em almoço" ou nada quando não há jornada aberta. Sem jornada configurada, a faixa mostra `--:--` em todas as plaquetas.

### Botões

- **Principal:** `--primary` cheio, texto `--on-primary`, 600, altura `44px`, `padding: 0 26px`. Hover: `--primary-hover`. Só um por região — no Painel é a próxima ação do ponto (`Registrar entrada`, `Registrar saída` ou `Retomar`).
- **Secundário:** `--surface`, borda `1px solid var(--line-strong)`, texto `--ink`. Hover: fundo `--notice-bg`.
- **Perigo** (excluir usuário, apagar regra): secundário com texto e borda `--late`; a confirmação usa o principal em `--late`.
- **Desabilitado:** opacidade `.5`, `cursor: not-allowed`. **Carregando:** o texto muda ("Registrando…") e a largura não varia (`min-width` fixada).

### Ações do ponto

Ficam no cabeçalho do Painel, à direita, na ordem secundários → principal: `Pausar`, `Almoço` (só se o almoço estiver habilitado), `Registrar saída`. Em `RESUME` aparece só `Retomar`; em `ENTRY`, só `Registrar entrada`. Sem jornada configurada, o lugar das ações vira um aviso com o link "Configurar jornada".

### Navegação (menu lateral)

- Fundo `--side`, borda direita `1px solid var(--side-edge)`.
- Nome "Controle de horas" no topo, 700, `--brand`.
- Itens em texto simples, `9px 22px`, `--side-muted`. Ativo: faixa de largura total em `--side-on` com texto `--side-on-ink` 700. Hover: texto `--side-ink`.
- Ordem: Painel, Histórico, Feriados, Ajustes de ponto*, Importação**, Jornada, Usuários*, Minha conta. (*gestor/admin, **admin — mesma regra de permissão de hoje.)
- No rodapé do menu: nome e papel do usuário, seletor de tema e "Sair".
- O item "Dashboard" passa a se chamar **Painel**; "Configuração" (usuários) passa a se chamar **Usuários**.

### Seletor de tema

Controle segmentado de três opções — **Claro · Noturno · Grafite** — no rodapé do menu e repetido em Minha conta. Substitui o botão "Tema claro/Tema escuro". Usa `role="radiogroup"`.

### Tabelas

- Contêiner `--surface`, borda `1px solid var(--line)`, raio `8px`, `padding: 18px 22px`; título de seção e subtítulo `--muted` acima.
- Cabeçalho: estilo rótulo, `--muted`, com linha de `2px solid var(--ink)` embaixo — é o "fio" do quadro de horários.
- Linhas: `padding: 10px`, divisória `1px solid var(--line)`, sem zebra. Hover da linha: fundo `--notice-bg` só em tabelas clicáveis.
- Horários em Overpass Mono 700; atraso em `--late`; horário ainda não batido como `--:--` em `--muted`.
- **Cartão da semana / Histórico:** colunas Dia | Entrada | Saída | Entrada | Saída | … | Total, uma linha por dia. Dias sem carga (fim de semana fora da escala, feriado, emenda, folga) mostram o nome do motivo em `--muted` ocupando as colunas de horário; falta mostra "Falta" em `--late`.
- Vazio: uma linha de texto `--muted` dentro do contêiner ("Nenhum horário registrado hoje."), sem ilustração.

### Campos e formulários

- Altura `44px`, fundo `--surface`, borda `1px solid var(--line-strong)` com 40% de opacidade em repouso e cheia no foco, raio `6px`. Rótulo acima, 600, 0.8125rem.
- Campo de hora (`type="time"`) usa Overpass Mono.
- Erro: borda `--late` e mensagem abaixo em `--late`, dizendo o problema e como resolver.
- **Dias de trabalho (`WorkDaysField`):** sete chips quadrados de `40px` (D S T Q Q S S); ligado = `--primary` cheio, desligado = `--surface` com borda.

### Avisos

- **Jornada não configurada / erro:** faixa de largura total com fundo `--late-bg`, texto `--ink`, link de ação em `--late`. Sem barra lateral colorida.
- **Feriado de hoje:** faixa `--notice-bg` com o nome do feriado em 700 e a frase do tipo (feriado, emenda, folga transferida).
- **Sucesso ao salvar:** mensagem curta em `--success` junto da ação, some sozinha após 4s; nunca toast flutuante.

### Modal (regra de feriado)

Painel `--surface` de até `32rem`, raio `8px`, véu atrás, título de seção no topo, ações no rodapé (secundário "Cancelar" e principal). Foco preso e `Esc` fecha. Usar modal só onde já existe hoje.

### Paginação

Texto "1–20 de 134" em `--muted` e dois botões secundários "Anterior"/"Próxima"; sem números de página em pílula.

### Login, cadastro e redefinição de senha (`AuthLayout`)

Tela dividida: à esquerda, uma região cobalto cheia com o nome "Controle de horas" e um relógio em plaquetas mostrando a hora atual de `America/Sao_Paulo`; à direita, o formulário sobre `--ground`, coluna de `24rem`. Em `≤ 42rem`, a região cobalto vira uma faixa de `120px` no topo.

## Do's and Don'ts

### Do:

- Mostrar todo horário e duração em Overpass Mono tabular.
- Usar a plaqueta para os números que o gestor lê de relance, e só para eles.
- Deixar o cobalto ocupar regiões inteiras (faixa, item ativo, botão principal).
- Reservar vermelho para atraso, negativo, falta e erro.
- Manter os três temas com o mesmo conjunto de variáveis e testar cada tela nos três.
- Manter a lógica de cálculo na API; o frontend só formata.

### Don't:

- Não usar sombra em cards, tabelas ou botões.
- Não usar gradiente de fundo, verde-menta ou glassmorphism.
- Não colocar rótulo pequeno em caixa alta acima de título.
- Não embrulhar cada número num card separado (o "hero metric" de SaaS); os números vivem juntos na faixa.
- Não usar emoji ou caractere unicode como ícone.
- Não usar barra colorida num lado só de um bloco para indicar estado.
- Não usar plaqueta para texto, nomes ou números que não sejam tempo.

## Plano de implementação

Só frontend; contratos da API não mudam. Cada etapa fecha com `npm run lint && npm run typecheck && npm test && npm run build` em `frontend/` e, ao final, `npm run test:e2e`.

1. **Tokens e temas** — reescrever `src/styles/variables.css` com as variáveis acima para `light`, `dark` e `graphite`; remover gradientes; trocar fontes no `index.html`; ampliar o `ThemeContext` para três temas (o script inline do `index.html` também).
2. **Shell** — `MainLayout` com menu lateral, seletor de tema e versão mobile; renomear Dashboard → Painel e Configuração → Usuários.
3. **Componente `FlapNumber`** e a faixa de plaquetas do Painel.
4. **Painel** — cabeçalho com ações, faixa, Horário padrão e Cartão da semana.
5. **Tabelas e formulários** — Histórico, Usuários, Feriados, Regras de feriado, Ajustes de ponto, Importação, Jornada, Minha conta, Dias fora da escala.
6. **AuthLayout** — login, cadastro, redefinição de senha.
7. **Revisão** — contraste nos três temas, foco por teclado, `prefers-reduced-motion`, larguras de 375 / 768 / 1440px, orçamento de 100 KiB de JS inicial.

Dados do "Cartão da semana" (web): o Painel busca a semana corrente (segunda a domingo) no endpoint de histórico já existente e a mostra com o componente compartilhado `TimeCardTable`, o mesmo do Histórico; "Registros de hoje" continua vindo do dashboard. Sem endpoint novo. No app mobile, a tela Hoje mostra só os registros do dia.
