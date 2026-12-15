# Proposal

## Why

Hoje o saldo desconta toda falta, atraso ou saída antecipada, e o funcionário não tem como explicar o motivo (atestado, consulta, compromisso autorizado). O único caminho é o ADMIN reescrever o ponto pelo ajuste administrativo, sem registro do porquê. A issue 19 ("Adicionar justificativa") pede um fluxo formal de justificativa com abono de minutos.

## What Changes

- O funcionário abre uma justificativa para uma data, com texto e os minutos que quer abonar (`requestedMinutes`).
- Quem já enxerga o funcionário (MANAGER da equipe direta, ADMIN da árvore de criação) aprova, ajustando os minutos (`approvedMinutes`), ou rejeita.
- O funcionário pode reenviar após uma rejeição; as rejeitadas ficam no histórico. Só uma justificativa ativa (`PENDING` ou `APPROVED`) existe por usuário e data.
- O ADMIN raiz (sem superior) tem a justificativa aprovada automaticamente, registrada com ele mesmo em `decided_by`.
- Os minutos aprovados entram como crédito no dia, no saldo diário, no banco de horas e no histórico, limitados ao déficit real do dia. O cálculo continua só na API.
- Nova migration com a tabela de justificativas e novos endpoints; web e Android consomem e exibem.

## Capabilities

### New Capabilities
- `hour-justifications`: ciclo de vida da justificativa (criar, listar, aprovar com ajuste, rejeitar, reenviar), permissões e auto-aprovação do ADMIN raiz.
- `hour-credit-balance`: como os minutos abonados entram no saldo do dia, no banco de horas e no histórico, e o limite pelo déficit do dia.

### Modified Capabilities

(nenhuma: o projeto ainda não tem specs em `openspec/specs/`)

## Impact

- Backend Go: nova migration `V20`, novo pacote de domínio para justificativas, rotas em `internal/httpapi`, e mudança em `worklogs` (`HourBank`, `dashboardAt`) e `history` para somar o crédito.
- API/OpenAPI: novos endpoints e campo de crédito nas respostas de dashboard e histórico.
- Frontend web: formulário do funcionário, fila de pendências do gestor e exibição do abono no histórico.
- Android (`android/`): consumo da API; sujeito ao andamento da change `migrar-mobile-para-kotlin`.
- Testes de caracterização de cálculo e de permissão são obrigatórios nos pacotes Go afetados.

## Fora de escopo

- Cancelamento da justificativa pelo funcionário depois de enviada.
- Notificações (e-mail ou push) ao gestor.
- Anexos (atestado em arquivo).
