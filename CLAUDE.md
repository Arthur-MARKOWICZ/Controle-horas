# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Idioma e postura

Documentação, commits e conversas são em português; código, identificadores e mensagens de erro são em inglês.

`ai-docs/AI_STUDY_GUARDRAILS.md` é instrução permanente deste repositório: este é um projeto de estudo. O modo padrão é **PAIR** (propor, criticar, explicar trade-offs, implementar em conjunto). Em arquitetura, modelagem de domínio, banco, segurança e concorrência, apresente opções antes de decidir sozinho. Boilerplate, refactors mecânicos, testes repetitivos e documentação podem ser automatizados livremente. O usuário pode trocar o nível com `MODO ESTUDO`, `MODO PAIR`, `MODO EXECUÇÃO` ou `MODO REVISÃO`.

## Commit e versionamento

- nunca fazer push ou pull ou request sem aprovacao
- nunca commitar sem aprovacao

## Comandos

`frontend/` e `mobile/` têm seu próprio `package.json` e `node_modules` (Node 24). A API é Go em `backend-go/`.

Há um `package.json` na raiz que existe apenas para o Lefthook. Depois de clonar, rode `npm install` na raiz uma vez: o script `prepare` instala o hook de `pre-commit`, que roda lint e testes unitários **só dos workspaces cujos arquivos entraram no commit**. Os testes de integração PostgreSQL ficam de fora do hook de propósito — eles são pulados sem `TEST_DATABASE_URL`, e exigir um banco de pé para commitar faria todo mundo usar `--no-verify`. Para rodar o hook sem commitar: `npm run hooks:run`.

```bash
# backend-go
go vet ./...
go test ./...          # integração com TEST_DATABASE_URL
go run ./cmd/migrate   # local; no container: docker compose run --rm backend migrate
go run ./cmd/server
go build -o /tmp/server ./cmd/server && go build -o /tmp/migrate ./cmd/migrate && go build -o /tmp/seed ./cmd/seed

# frontend
npm run dev
npm run lint && npm run typecheck && npm test && npm run build
npm run test:e2e       # Playwright/Chromium; sobe o dev server em 127.0.0.1:4173

# mobile
npm start              # expo start
npm test               # jest --runInBand
```

Um teste isolado:

```bash
go test ./internal/worklogs -run 'NomeDoCaso'   # backend-go
npm test -- -t "nome do caso"                   # frontend (vitest) / mobile (jest)
```

Os testes de integração PostgreSQL do backend são pulados sem `TEST_DATABASE_URL`; com ele, a suíte roda as migrations no banco apontado. Use um banco descartável:

```bash
TEST_DATABASE_URL=postgresql://postgres:postgres@localhost:5432/controle_horas_test go test ./...
```

App Android (`android/`, Kotlin; JDK com `javac` e Android SDK 37.0, veja `ai-docs/android.md`):

```bash
cd android
./gradlew assembleDebug lintDebug testDebugUnitTest testReleaseUnitTest   # o que o CI roda
./gradlew testDebugUnitTest --tests '*SessionAuthenticatorTest'            # um teste isolado
ANDROID_KEYSTORE_PATH=... ANDROID_KEYSTORE_PASSWORD=... ANDROID_KEY_ALIAS=... ANDROID_KEY_PASSWORD=... VERSION_CODE=N ./gradlew bundleRelease   # AAB assinado; keystore fora do repo
```

Stack completa local (web + API em `http://localhost:8080`, Swagger em `/swagger-ui.html`):

```bash
docker compose -f docker-compose.local.yml up --build
```

Antes de entregar qualquer mudança: vet/testes/build do workspace Go afetado, ou lint/typecheck/testes/build do frontend/mobile. O CI (`.github/workflows/ci.yml`) roda em todo push e em todo pull request: job `backend-go` (vet, test, build) com PostgreSQL 16 real, lint/typecheck/testes/build do frontend, imagens Docker e a suíte Playwright num job próprio. A imagem publicada como `BACKEND_IMAGE` é a Go (`backend-go/Dockerfile`). Reprova o frontend se o JS inicial gzipado passar de 100 KiB.

## Arquitetura

Monorepo: `backend-go/` (API), `frontend/` (React SPA), `mobile/` (Expo, JavaScript; em migração para `android/`, Kotlin) e infra (`nginx/`, `docker-compose.*.yml`, `load/`). Em produção só o Nginx expõe porta: ele serve a SPA e faz proxy de `/api/`, `/health`, `/ready`, `/actuator/health` e das rotas OpenAPI para o backend Go na rede privada do Compose.

### Backend

Fluxo fixo `rota/handler → service → repository → SQL parametrizado`. Sem ORM, sem container de DI, sem Redis: `cmd/server/main.go` é o composition root — cria pool, os repositories e os services, e registra as rotas. Injeção é explícita por construtor.

- `cmd/server` — composition root HTTP.
- `cmd/migrate` — aplica migrations embutidas.
- `cmd/seed` — fixtures do ambiente de carga (`controle_horas_load` + `LOAD_TEST_CONFIRM=seed`).
- `internal/httpapi/` — rotas, middleware, envelope e OpenAPI.
- `internal/database/` — pool `pgx`, transações e migrations `V<n>__*.sql` embutidas.
- `internal/<domínio>/` — auth, users, worklogs, history, files, holidays.
- `internal/timeutil/` — aritmética de fuso em `America/Sao_Paulo`, incluindo partição de intervalos na meia-noite.
- `internal/domain/` — tipos e contratos de resposta.

Toda resposta pública usa o envelope `{ success, message, data }` com status HTTP semântico; erros de `internal/apperr` são mapeados no handler HTTP.

### Migrations

`backend-go/internal/database/migrations/V<n>__descricao.sql`, aplicadas em ordem numérica pelo runner Go (lock consultivo, uma transação por migration). Nunca editar uma migration já aplicada: criar a próxima. Em produção: `docker compose -f docker-compose.prod.yml run --rm backend migrate`.

### Sessões

Access JWT de 15 min (`sub`, `jti`, `type=access`) e refresh de 30 dias rotacionado a cada uso — só o SHA-256 do refresh é persistido, e reutilização revoga a família inteira. Web: access em memória, refresh em cookie `HttpOnly`/`SameSite=Strict`/`Path=/api/auth`. Mobile nativo: `/api/auth/mobile/*` com access e refresh no `SecureStore`; Expo Web usa as rotas web com cookie. O login biométrico guarda uma credencial aleatória por aparelho (só o SHA-256 no banco) e troca por uma sessão normal.

### Frontend

`src/services/api.ts` é o único ponto de rede: guarda o access token em memória, envia `credentials: 'include'`, compartilha uma única renovação concorrente entre chamadas paralelas, repete cada requisição no máximo uma vez após 401 e interpreta erro JSON mesmo em download tratado como blob. Contratos HTTP ficam em `src/types/api.ts`. Páginas em `src/pages/` são carregadas com `React.lazy`; `src/routes/` traz `ProtectedRoute` e `RoleRoute`. Testes ficam colocados junto do código (`src/**/*.test.ts(x)`); o E2E vive em `frontend/e2e/`.

### Regras de domínio

Saldo, jornada, banco de horas e saída prevista são calculados **pela API**; web e mobile apenas formatam ou mostram preview. Ao mudar cálculo, mexer no service, não no cliente.

- Cadastro público cria um ADMIN raiz com `created_by` nulo (nova organização). ADMIN enxerga apenas sua árvore de criação; MANAGER, sua equipe direta.
- Carga diária é líquida: entrada/saída menos o almoço configurado.
- Dias fora da escala têm carga efetiva zero; dia útil passado sem registro vira falta.
- Sessão aberta conta até o instante atual; intervalos que cruzam meia-noite são particionados em `America/Sao_Paulo`.
- O último fechamento define `nextAction`: `ENTRY`, `PAUSE_OR_EXIT` ou `RESUME`.
- Datas civis em `YYYY-MM-DD`; instantes em ISO-8601 com timezone explícito.
- Índice único garante um único ponto aberto por usuário; a violação vira HTTP 409.
- Justificativa: o funcionário pede minutos de abono por data; o gestor (equipe direta) ou ADMIN (árvore) aprova ajustando o valor ou rejeita. O abono é crédito do dia limitado ao déficit real e entra no saldo, no histórico e no banco de horas; só uma justificativa ativa por usuário e data, e o ADMIN raiz é auto-aprovado.
- Férias: o usuário pede um período; gestor (equipe direta) ou ADMIN (árvore) aprova ou rejeita, e qualquer ADMIN é auto-aprovado. Só férias `APPROVED` zeram a carga dos dias daquele usuário (entram no calendário como `VACATION`, junto dos feriados), sem falta nem débito; não se sobrepõem e só se cancelam antes do início.
- Upload: um arquivo, até 2 MB e 5.000 linhas, com savepoint por linha.
- Usuário não é apagado, é **desativado** (`users.deactivated_at`): só ADMIN, dentro da própria árvore de criação, nunca a si mesmo e só depois de reatribuir a equipe direta. Conta desativada não autentica por nenhum caminho e o histórico de ponto é preservado; pode ser reativada.

Correção de cálculo, permissão ou autenticação exige teste de caracterização no pacote Go correspondente.

## Cobertura e carga

O ambiente de carga (`load/`) limita Nginx + API + PostgreSQL a 1 vCPU e 960 MiB somados, com k6 fora desse orçamento; `./load/run.sh guarantee-10` e `./load/run.sh capacity`. O seed usa apenas o banco descartável `controle_horas_load` e exige `LOAD_TEST_CONFIRM=seed` (binário `seed` da imagem Go).

## Documentação e regras

`ai-docs/*.mdc` (`architecture`, `backend`, `frontend`, `coding-standards`, `project-context`) são a referência vigente da stack Go + React — consulte antes de mudanças estruturais. Também há `ai-docs/deployment.md`, `security-typescript.md` (histórico), `security-audit.md` e `admin-role-audit.md`.

As regras em `.cursor/rules/` descrevem a era Java/Spring/Flyway e estão **desatualizadas**; delas continuam valendo apenas os princípios gerais — camadas, SOLID, nomes de domínio em inglês sem abreviação, regra de negócio só no service, sem números mágicos, sem duplicação, commits pequenos no estilo `feat:`/`fix:`/`refactor:`/`docs:`.
