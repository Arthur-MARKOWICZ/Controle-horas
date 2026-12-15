# Design

## Context

Ver proposal.md (Why). Estado atual observado:
- `worklogs.WorkTime.HourBank` soma `trabalhado - carga efetiva` por data; falta é um dia passado sem minutos, a partir de `absenceStartDate`, e não tem linha em `work_logs`.
- `Service.dashboardAt` calcula o saldo do dia e chama `calculateHourBank`; o histórico (`internal/history`) tem seu próprio cálculo por dia.
- Visibilidade já existe em `users.RequireAccess` (MANAGER na equipe direta, ADMIN na árvore); as rotas de ajuste admin estão em `httpapi/routes_users.go`.
- Há índice único parcial para ponto aberto; migrations vão em `backend-go/internal/database/migrations` (última: `V19`).

## Goals / Non-Goals

**Goals:**
- Crédito de minutos aplicado em um único ponto do cálculo, reutilizado por dashboard, banco de horas e histórico.
- Regras de permissão sem nova matriz: reaproveitar `RequireAccess`.

**Non-Goals:**
- Notificações, anexos, cancelamento pelo funcionário e limite de retroatividade.

## Decisions

1. **Tabela própria `hour_justifications`** (`id`, `user_id`, `date`, `text`, `requested_minutes`, `approved_minutes`, `status`, `decided_by`, `decided_at`, `decision_note`, `created_at`), com `CHECK` de status (`PENDING|APPROVED|REJECTED`), minutos positivos e coerência entre status e campos de decisão. Alternativa descartada: coluna em `work_logs`, porque a falta não tem linha.
2. **Unicidade por índice parcial** `UNIQUE (user_id, date) WHERE status <> 'REJECTED'`; a violação vira HTTP 409, como no ponto aberto. Alternativa: sobrescrever a linha rejeitada, descartada por perder o histórico.
3. **Crédito entra em `WorkTime.HourBank` e no cálculo diário** recebendo um mapa `date -> approvedMinutes`, carregado em uma consulta por período (nunca por dia). A cada data contada, `crédito = min(approved, max(0, carga - trabalhado))`. O teto é aplicado no cálculo, não só na aprovação, porque um ajuste administrativo posterior pode reduzir o déficit.
4. **Validação do déficit na criação e na aprovação** no service (mesma função de déficit do dia), para dar erro claro; o cálculo continua defensivo (decisão 3).
5. **Auto-aprovação do ADMIN raiz** no service de justificativas: `role = ADMIN` e `created_by` nulo gera `APPROVED` com `decided_by = próprio id`. Qualquer outra pessoa não decide a própria justificativa (403).
6. **Endpoints** (envelope padrão): `POST /api/users/me/justifications`, `GET /api/users/me/justifications`, `GET /api/justifications/pending`, `POST /api/justifications/{id}/approve` (`approvedMinutes`), `POST /api/justifications/{id}/reject` (`note` opcional). A fila filtra pela visibilidade do ator.
7. **Respostas** de dashboard e histórico ganham `creditedMinutes` por dia; os clientes só exibem.

## Risks / Trade-offs

- [Cálculo do histórico divergir do banco de horas] → mesma função de crédito compartilhada e teste de caracterização cobrindo os dois caminhos.
- [Ajuste admin reduz o déficit depois da aprovação] → teto aplicado no cálculo (decisão 3), com teste.
- [Dia atravessando a meia-noite] → déficit usa os minutos por data já particionados em `America/Sao_Paulo` (`timeutil`).
- [Android em migração] → entregar API e web primeiro; o Android consome depois sem mudar a API.
- [Sem limite de retroatividade] → qualquer data passada pode ser justificada; assumido por simplicidade e registrado como pendência de produto.

## Migration Plan

Aplicar `V20` com `docker compose run --rm backend migrate`. É aditiva (tabela nova e índices), sem alterar dados existentes; rollback é remover a tabela, pois nada depende dela antes do deploy do código.
