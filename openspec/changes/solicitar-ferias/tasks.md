# Tasks

## 1. Banco de dados

- [x] 1.1 Criar a migration `V21__add_vacations.sql` (extensão `btree_gist`, tabela `vacations`, `CHECK`s e constraint `EXCLUDE` de sobreposição) e verificar com `TEST_DATABASE_URL ... go test ./internal/database/...` que ela aplica, que períodos sobrepostos ativos do mesmo usuário violam a constraint e que períodos adjacentes ou de usuários diferentes não violam

## 2. Férias como dia de folga

- [x] 2.1 Adicionar `KindVacation` e `SourceVacation` em `internal/domain` e `holidaycal.Merge(sources ...Source)` em `internal/holidaycal`, verificando com testes de caracterização (dia de folga vence dia normal, empate fica com o feriado, feriado movido coberto por férias)
- [x] 2.2 Criar o repository de `internal/vacations` com a consulta de férias `APPROVED` que cruzam um período e implementar `holidaycal.Source` (um `Day` por data dentro da janela), verificando com teste de integração PostgreSQL que só férias aprovadas do próprio usuário entram
- [x] 2.3 Injetar a fonte combinada (feriados + férias) em `worklogs`, `history` e `justifications` no composition root, verificando com testes de service que o dia de férias tem carga zero, não vira falta, não debita o banco de horas e que ponto batido vira saldo positivo com `WorkedOnHoliday`
- [x] 2.4 Verificar com teste que `PENDING`, `REJECTED` e `CANCELLED` não alteram a carga e que justificar um dia de férias é recusado por falta de déficit

## 3. Solicitações na API

- [x] 3.1 Implementar criação e listagem das próprias férias no service, com validação de datas, limite de 366 dias e `409` na sobreposição, verificando com testes unitários dos cenários de `vacation-requests`
- [x] 3.2 Implementar aprovação, rejeição, cancelamento antes do início e auto-aprovação de qualquer ADMIN, verificando com testes de service e de integração PostgreSQL (ADMIN raiz e subordinado, autodecisão de MANAGER, cancelar iniciada, cancelar de outro usuário)
- [x] 3.3 Registrar as rotas e a fila de pendências com a visibilidade de `RequireAccess` e atualizar o OpenAPI (incluindo o valor `VACATION` e o `scope` fixo), verificando com testes de permissão em `internal/httpapi` (MANAGER da equipe, fora da visibilidade, funcionário sem fila)
- [x] 3.4 Rodar `go vet ./... && go test ./...` e `go build` dos três binários

## 4. Frontend web

- [x] 4.1 Adicionar tipos em `src/types/api.ts` e chamadas em `src/services/` para as férias, verificando com teste unitário do serviço
- [x] 4.2 Criar o formulário de solicitação, a lista das próprias férias com cancelamento e a fila de pendências do gestor com aprovar e rejeitar, verificando com testes de componente
- [x] 4.3 Mostrar "Férias" no histórico e no calendário pelo `kind`, verificando com teste de componente e atualizar `ai-docs` com o fluxo e o cálculo, conferindo que os endpoints documentados batem com o OpenAPI
- [x] 4.4 Rodar `npm run lint && npm run typecheck && npm test && npm run build` e conferir o limite de 100 KiB de JS inicial

## Workflow follow-up

- Consumir os novos endpoints no `android/` depois de concluída a change `migrar-mobile-para-kotlin`.
- Arquivar a change depois do review e do merge.
