# Backend Go (Controle de Horas)

Porta em Go 1.22 (`net/http`, sem framework) do backend TypeScript/Fastify. A fonte da verdade continua sendo o TypeScript: envelope `{ success, message, data }`, status HTTP, mensagens e contratos JSON devem sair iguais.

Este binário **não aplica migrations na subida** — o Dockerfile TypeScript também não. Use `cmd/migrate` (ou o runner TypeScript) contra o mesmo PostgreSQL.

## Requisitos

- Go 1.22
- PostgreSQL 16
- Variáveis de ambiente iguais às do backend TS (`DATABASE_URL`, `JWT_ACCESS_SECRET`, `JWT_REFRESH_SECRET`, …). Ver `internal/config`.

## Rodar

```bash
cd backend-go
# opcional: arquivo .env no cwd (mesmo formato do TS; não sobrescreve o ambiente)
export DATABASE_URL='postgresql://postgres:postgres@127.0.0.1:5432/controle_horas'
export JWT_ACCESS_SECRET='a-secret-that-is-at-least-32-bytes'
export JWT_REFRESH_SECRET='another-secret-that-is-32-bytes-min'
go run ./cmd/migrate
go run ./cmd/server
```

A API escuta em `PORT` (padrão 8080), no mesmo conjunto de rotas que o Fastify: `/health`, `/ready`, `/actuator/health`, `/api/...`. Com `OPENAPI_ENABLED=true` (padrão fora de production), `/v3/api-docs` devolve o documento OpenAPI e `/swagger-ui.html` redireciona para `/swagger-ui/`.

Parada graciosa em SIGINT/SIGTERM (`http.Server.Shutdown`).

## Testes

```bash
gofmt -w .
go vet ./...
go test ./...                          # unitários; integração é pulada sem TEST_DATABASE_URL
TEST_DATABASE_URL='postgresql://postgres:postgres@127.0.0.1:55432/controle_horas_test?sslmode=disable' \
  go test -race -count=1 ./...
```

Não use as portas 5432/5433 para o banco de teste. Um Postgres local típico deste porte:

```bash
docker start controle-horas-go-test-pg   # se o container já existir
```

Cobertura da camada HTTP: `go test -coverprofile=cover.out ./internal/httpapi && go tool cover -func=cover.out`.

## Imagem

O contexto do build é `backend-go/` (`go.mod` vive ali). A imagem contém dois binários em `/usr/local/bin`: `server` (padrão do `CMD`) e `migrate`. As migrations vão embutidas no binário (`go:embed` em `internal/database`); o runtime **não** copia `.sql` à parte.

```bash
# a partir de backend-go/
docker build -t controle-horas-backend-go .
# a partir da raiz do repositório:
docker build -t controle-horas-backend-go backend-go
```

Runtime Alpine 3.20, usuário não-root `app`, `ca-certificates` e `wget` (TLS para sync de feriados/SMTP e o healthcheck `wget -q --spider http://127.0.0.1:8080/ready`). `HEALTHCHECK` no Dockerfile: interval 5s, timeout 3s, retries 12, start-period 5s. As migrations **não** rodam no `CMD` (igual ao `backend/Dockerfile` TypeScript).

Nos Compose (`docker-compose.local.yml` e `load/docker-compose.yml`), o one-shot usa a mesma imagem com `command: ["migrate"]`. Produção continua com `image: ${BACKEND_IMAGE}` e o `CMD` padrão (`server`).

## Convenções

Ver `CONVENTIONS.md`. Código e mensagens de erro em inglês; documentação em português.
