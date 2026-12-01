# Controle de Horas

Monorepo para registro de jornada, pausas, almoço, histórico, banco de horas, importação/exportação e gestão multiempresa.

## Stack principal

| Camada | Tecnologias |
| --- | --- |
| API | Go 1.22 (`net/http`, `pgx`) |
| Web | React 19, TypeScript, Vite, React Router e React Hook Form |
| Mobile | React Native/Expo em JavaScript |
| Dados | PostgreSQL 16 e migrations SQL V1–V19 |
| Produção | Nginx Alpine, backend Go Alpine e PostgreSQL Alpine |

O backend segue `Route → Handler → Service → Repository → PostgreSQL`. Não há ORM, container de DI, Redis, PM2 ou servidor Node para o React.

## Execução local com Docker

```bash
docker compose -f docker-compose.local.yml up --build
```

A aplicação web e a API ficam em `http://localhost:8080`. OpenAPI fica em `/swagger-ui.html` quando `OPENAPI_ENABLED=true`. Para incluir o Expo nativo:

```bash
docker compose -f docker-compose.local.yml --profile native up --build
```

## Execução manual

```bash
# API
cd backend-go
cp .env.example .env
# edite .env e exporte as variáveis (ou use um loader local)
go run ./cmd/migrate
go run ./cmd/server

# Web
cd ../frontend
npm ci
npm run dev

# Mobile
cd ../mobile
npm ci
npm start
```

## Validação

```bash
cd backend-go
go vet ./...
go test ./...
go build -o /tmp/server ./cmd/server && go build -o /tmp/migrate ./cmd/migrate && go build -o /tmp/seed ./cmd/seed

cd ../frontend
npm run lint
npm run typecheck
npm test
npm run test:coverage
npm run test:e2e
npm run build

cd ../mobile
npm test
npm run test:coverage
npx expo export --platform web
```

## Carga

O ambiente descartável de carga limita Nginx, backend e PostgreSQL a 1 vCPU e 960 MiB somados; o k6 fica fora desse orçamento. Consulte [load/README.md](load/README.md) para preparar usuários sintéticos, garantir 10 usuários simultâneos ou executar a rampa de capacidade.

Os relatórios de cobertura do web e do mobile ficam em `frontend/coverage/` e `mobile/coverage/`. O E2E web usa Playwright/Chromium e cobre o fluxo administrativo de criação de ponto no navegador.

Os testes PostgreSQL do backend rodam quando `TEST_DATABASE_URL` está definido. O CI usa PostgreSQL 16 real, executa as migrations, os testes de integração Go e os builds das imagens.

## Configuração da API

Variáveis principais: `DATABASE_URL`, `DB_POOL_MAX`, `JWT_ACCESS_SECRET`, `JWT_REFRESH_SECRET`, `JWT_ACCESS_TTL_SECONDS`, `JWT_REFRESH_TTL_SECONDS`, `BCRYPT_ROUNDS`, `COOKIE_SECURE`, `CORS_ALLOWED_ORIGINS`, `TIME_ZONE`, `PORT`, `NODE_ENV` e `OPENAPI_ENABLED`. Para o reset por e-mail, configure `SMTP_URL`, `SMTP_FROM` e `PUBLIC_APP_URL` (a URL pública do frontend, sem barra final). Consulte [backend-go/.env.example](backend-go/.env.example).

O ambiente solicitado usa somente HTTP e `COOKIE_SECURE=false`. Isso não protege credenciais ou tokens contra interceptação de transporte; `HttpOnly` e `SameSite=Strict` mitigam classes específicas de ataque, mas não substituem HTTPS.

## Documentação

- [Arquitetura](ai-docs/architecture.mdc)
- [Backend](ai-docs/backend.mdc)
- [Frontend](ai-docs/frontend.mdc)
- [Padrões](ai-docs/coding-standards.mdc)
- [Deploy, backup e rollback](ai-docs/deployment.md)
- [Segurança (histórico da era TypeScript)](ai-docs/security-typescript.md)
