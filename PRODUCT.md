# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

- **Primário na web:** gestor ou admin, no computador, administrando a equipe: ajustes de ponto, feriados e regras de feriado, jornadas, usuários e importação de planilhas. Também bate o próprio ponto e acompanha o próprio saldo.
- **Funcionário:** usa principalmente o app mobile (Expo) para bater ponto; na web, quando usa, vê dashboard, histórico e feriados.

## Product Purpose

Registrar ponto (entrada, pausa, almoço, retomada, saída) e calcular jornada, saldo do dia, banco de horas e saída prevista. Os cálculos são da API; o cliente só formata. Sucesso: o gestor confia nos números e resolve ajustes sem planilha paralela.

## Operating Context

- Organização em árvore: cadastro público cria um ADMIN raiz; ADMIN vê sua árvore de criação, MANAGER sua equipe direta.
- Datas civis `YYYY-MM-DD`, fuso `America/Sao_Paulo`; intervalos que cruzam meia-noite são particionados.
- Feriados nacionais, emendas (BRIDGE) e folgas transferidas (OBSERVED) alteram a carga do dia.
- Importação: um arquivo (CSV/XLSX), até 2 MB e 5.000 linhas.

## Capabilities and Constraints

- Páginas: login, cadastro, redefinição de senha, dashboard, histórico, feriados, regras de feriado, ajustes de ponto, importação, jornada, minha conta, usuários, dias fora da escala.
- Stack: React 19 + Vite, CSS Modules, sem biblioteca de UI. JS inicial gzipado ≤ 100 KiB (o CI reprova acima disso).
- Tema claro e escuro existentes.
- O redesign mexe só no frontend; contratos da API não mudam.

## Brand Commitments

- Só o nome "Controle de horas" é obrigatório. Paleta, tipografia, logo e componentes podem ser substituídos.
- Anti-referência explícita do usuário: o visual atual — paleta verde-menta, gradientes radiais no fundo, tudo em cards arredondados com sombra, sem personalidade ("cara de IA").

## Evidence on Hand

Nenhum depoimento, cliente ou métrica real. Não inventar.

## Product Principles

1. Números são a interface: saldo, banco de horas e saída prevista têm de ser lidos de relance e sem ambiguidade de sinal.
2. O gestor trabalha em volume: tabelas, filtros e ajustes valem mais que decoração.
3. Ação do ponto sempre óbvia: o próximo passo (`nextAction`) nunca exige procurar.
4. Linguagem de domínio brasileira de RH/ponto, direta, sem jargão de SaaS.
