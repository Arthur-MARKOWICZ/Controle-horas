# Tasks

## 1. Banco de dados

- [x] 1.1 Criar a migration `V20__add_hour_justifications.sql` (tabela, `CHECK`s e índice único parcial) e verificar com `TEST_DATABASE_URL ... go test ./internal/database/...` que ela aplica e que duas justificativas ativas no mesmo dia violam o índice

## 2. Cálculo do crédito

- [x] 2.1 Adicionar a função de déficit do dia e o crédito limitado (`min(aprovado, déficit)`) em `internal/worklogs` e verificar com testes de caracterização (falta total, déficit parcial, dia sem déficit, dia fora da escala)
- [x] 2.2 Passar o mapa de créditos para `HourBank` e `dashboardAt`, carregando-o em uma consulta por período, e verificar com testes que o saldo do dia e o banco de horas somam o crédito
- [x] 2.3 Aplicar o mesmo crédito no cálculo diário de `internal/history` e expor `creditedMinutes`, verificando com teste que histórico e banco de horas concordam

## 3. Justificativas na API

- [x] 3.1 Criar o pacote de justificativas (repository SQL parametrizado e service) com criação, validação de data e de minutos, e verificar com testes unitários dos cenários da spec `hour-justifications`
- [x] 3.2 Implementar aprovação com ajuste, rejeição, reenvio e auto-aprovação do ADMIN raiz, verificando com testes de service e de integração PostgreSQL
- [x] 3.3 Registrar as rotas e a fila de pendências com a visibilidade de `RequireAccess`, e atualizar o OpenAPI, verificando com testes de permissão (MANAGER da equipe, fora da visibilidade, autodecisão)
- [x] 3.4 Rodar `go vet ./... && go test ./...` e `go build` dos três binários

## 4. Frontend web

- [x] 4.1 Adicionar tipos em `src/types/api.ts` e chamadas em `src/services/api.ts`, verificando com teste unitário dos serviços
- [x] 4.2 Criar o formulário do funcionário e a lista das próprias justificativas, verificando com teste de componente
- [x] 4.3 Criar a fila de pendências do gestor com aprovação ajustável e rejeição, e mostrar o abono no histórico, verificando com testes de componente
- [x] 4.4 Rodar `npm run lint && npm run typecheck && npm test && npm run build` e conferir o limite de 100 KiB de JS inicial

## 5. Android e documentação

- [x] 5.1 Consumir os novos endpoints no `android/` (tela de justificar e de pendências) depois de concluída a change `migrar-mobile-para-kotlin`, verificando com `./gradlew testDebugUnitTest`
- [x] 5.2 Atualizar `ai-docs` com o fluxo e o cálculo do abono, verificando que os endpoints documentados batem com o OpenAPI

## Workflow follow-up

- Arquivar a change depois do review e do merge da issue 19.
