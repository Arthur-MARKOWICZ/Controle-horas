# Design

## Context

Ver proposal.md (Why). Estado atual observado:
- Todo saldo, falta e banco de horas passa por `timeutil.EffectiveWorkload(date, ..., calendar)`, que só pergunta `calendar.IsDayOff(date)`. O `holidaycal.Calendar` é montado por `holidays.Service.CalendarFor` (a fonte `holidaycal.Source` injetada em `worklogs`, `history` e `justifications`).
- `holidaycal.Build` já garante que uma data que é folga por qualquer motivo continua folga. `history` usa `calendar.DayOn(date)` para listar o dia e marcar `WorkedOnHoliday`.
- Justificativas (`internal/justifications`) já implementam fila, `RequireAccess`/`CanAccess`, auto-aprovação e `409` por índice único; este design reaproveita esse molde. O déficit de um dia de folga já é zero, então justificar um dia de férias é recusado sem código novo.
- Migrations em `backend-go/internal/database/migrations` (última: `V20`).

## Goals / Non-Goals

**Goals:**
- Férias entram no cálculo por uma única costura (o calendário), sem alterar `EffectiveWorkload` nem os cálculos de saldo.
- Permissões sem nova matriz: mesma visibilidade das justificativas.

**Non-Goals:**
- Direito a dias, ajuste de datas pelo aprovador, notificações, retroatividade e Android (ver proposal.md, Fora de escopo).

## Decisions

1. **Tabela própria `vacations`** (`id`, `user_id`, `start_date`, `end_date`, `note`, `status`, `decided_by_id`, `decided_at`, `decision_note`, `created_at`), com `CHECK` de status (`PENDING|APPROVED|REJECTED|CANCELLED`), `end_date >= start_date` e coerência entre status e campos de decisão. Alternativa descartada: uma linha por dia, que complica cancelamento e listagem sem ganho de cálculo.
2. **Sobreposição por constraint no banco**: `EXCLUDE USING gist (user_id WITH =, daterange(start_date, end_date, '[]') WITH &&) WHERE (status IN ('PENDING','APPROVED'))`, exigindo `CREATE EXTENSION IF NOT EXISTS btree_gist` na migration. A violação vira HTTP 409, como no ponto aberto e nas justificativas. Alternativa: checar no service, descartada por corrida entre duas requisições.
3. **Férias como fonte de calendário.** `vacations.Service` implementa `holidaycal.Source`: carrega as férias `APPROVED` do usuário que cruzam `[startDate, endDate]` em uma consulta e devolve um `Calendar` com um `Day` por data do período dentro da janela. A união com os feriados é feita por `holidaycal.Merge(sources ...Source)`, que o composition root (`httpapi/server.go`) injeta no lugar de `holidayService` em `worklogs`, `history` e `justifications`. Regra de união: dia de folga vence dia que não é folga; empate fica com a primeira fonte (feriado), cumprindo o spec "Vacation coexists with holidays".
4. **Novo tipo de dia `KindVacation` (`VACATION`) e `SourceVacation`.** O `Day` de férias usa `Holiday{ID: id da férias, Name: "Férias", Date: a própria data}`. Como o contrato de `HolidayDayResponse` não permite escopo nulo, o campo `scope` recebe um valor fixo documentado no OpenAPI e o cliente decide pelo `kind`. Alternativa descartada: campo novo `vacation` no histórico, que obrigaria clientes e exportação a tratar dois campos para o mesmo conceito de "dia de folga".
5. **Hora trabalhada em dia de férias** reaproveita `WorkedOnHoliday` do `history`, que já vale para qualquer `DayOn` não nulo; nada muda no cálculo.
6. **Auto-aprovação de qualquer ADMIN** no service: `role = ADMIN` gera `APPROVED` com `decided_by` igual ao próprio. Diferente de `justifications`, não há ramo por `created_by`. MANAGER e funcionário nunca decidem a própria solicitação (403).
7. **Endpoints** (envelope padrão): `POST /api/users/me/vacations`, `GET /api/users/me/vacations`, `POST /api/vacations/{id}/cancel`, `GET /api/vacations/pending`, `POST /api/vacations/{id}/approve`, `POST /api/vacations/{id}/reject` (`note` opcional). A fila filtra pela visibilidade do ator, como em `justifications`.
8. **Datas e limites** validados no service em `America/Sao_Paulo`: `startDate >= hoje`, `endDate >= startDate`, período de no máximo 366 dias (limita a expansão do calendário). Cancelar exige `startDate > hoje`.
9. **Cliente só exibe**: o cálculo fica na API; o web ganha formulário, fila e rótulo "Férias" no histórico.

## Risks / Trade-offs

- [Constraint `EXCLUDE` exige `btree_gist`, que precisa de privilégio na criação] → a imagem `postgres:16` já inclui a extensão e o runner roda como dono do banco; validar no teste de integração e no CI.
- [Aprovar férias com início já passado não ocorre, mas aprovar após o início é possível (a solicitação ficou `PENDING` até lá)] → o efeito é retroativo só a partir de `startDate`, por decisão do aprovador; assumido e registrado.
- [Cancelamento de férias `APPROVED` antes do início altera o calendário futuro] → permitido; passado fica travado (decisão 8).
- [Calendário mais caro com muitas férias no banco de horas de vários anos] → uma consulta por período e expansão limitada a 366 dias por solicitação.
- [Valor de `scope` artificial em `VACATION`] → documentar no OpenAPI e cobrir com teste de contrato; reavaliar se surgir um segundo tipo de dia de folga individual.
- [Dois ADMIN subordinados se auto-aprovam sem que o superior veja] → assumido por decisão do dono do projeto; o registro de `decided_by` mantém a trilha.

## Migration Plan

Aplicar `V21` com `docker compose run --rm backend migrate`. É aditiva (extensão, tabela e constraint novas), sem alterar dados existentes; rollback é remover a tabela, pois nada depende dela antes do deploy do código.
