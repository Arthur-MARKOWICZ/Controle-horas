# Proposal

## Why

Hoje não existe como dizer ao sistema que um usuário está de férias. Os dias do período continuam com carga cheia, viram falta e derrubam o saldo e o banco de horas, e a única saída é cada ADMIN reescrever pontos ou abonar dia a dia. Feriados já zeram a carga de um dia pelo calendário; férias são o mesmo efeito, mas por usuário e por período.

## What Changes

- O usuário solicita férias informando data inicial e final (`startDate`, `endDate`) e uma observação opcional.
- Quem já enxerga o usuário decide: MANAGER na equipe direta, ADMIN na árvore de criação. Aprovar ou rejeitar, sem ajuste de datas.
- Qualquer ADMIN tem as próprias férias aprovadas automaticamente, registrado com ele mesmo em `decided_by`. Os demais papéis nunca decidem a própria solicitação.
- O solicitante pode cancelar a solicitação enquanto o período ainda não começou.
- Férias `APPROVED` tornam cada dia do período um dia de folga para aquele usuário: carga efetiva zero, sem falta, sem débito no saldo ou no banco de horas. Enquanto `PENDING`, os dias seguem normais.
- Ponto batido em dia de férias conta como hora trabalhada a mais (mesmo tratamento de `WorkedOnHoliday`).
- O histórico e o calendário mostram o dia como "Férias". O cálculo continua só na API.
- Nova migration com a tabela de férias e novos endpoints; a web consome e exibe.

## Capabilities

### New Capabilities
- `vacation-requests`: ciclo de vida da solicitação (criar, listar, aprovar, rejeitar, cancelar), validação de período, sobreposição, permissões e auto-aprovação do ADMIN.
- `vacation-day-off`: como férias aprovadas entram no calendário do usuário como dia de folga, no saldo, no banco de horas e no histórico.

### Modified Capabilities

(nenhuma: o projeto ainda não tem specs em `openspec/specs/`)

## Impact

- Backend Go: nova migration `V21`, novo pacote `internal/vacations`, rotas em `internal/httpapi`, uma fonte de calendário que combina feriados e férias em `internal/holidaycal`, e um novo tipo de dia (`KindVacation`) em `internal/domain`. `timeutil.EffectiveWorkload` não muda.
- API/OpenAPI: novos endpoints e o novo valor `VACATION` nas respostas que já trazem `holiday` (calendário, histórico, exportação).
- Frontend web: formulário do usuário, fila de pendências do gestor e rótulo "Férias" no histórico.
- Testes de caracterização de cálculo e de permissão são obrigatórios nos pacotes Go afetados.

## Fora de escopo

- Saldo ou direito a dias de férias (30 dias, períodos mínimos, venda de férias).
- Ajuste das datas pelo aprovador, notificações (e-mail ou push) e anexos.
- Solicitação com início no passado e cancelamento de férias já iniciadas, porque alterariam saldo retroativo.
- Android (`android/`): fica para depois, consumindo a API sem mudá-la, sujeito ao andamento da change `migrar-mobile-para-kotlin`.
