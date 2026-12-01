# Convenções do backend Go

Porte do backend TypeScript (`../backend/`). A fonte da verdade continua sendo o TS: nomes de campos JSON, envelope `{ success, message, data }`, status HTTP, mensagens de erro e schema SQL têm de sair **idênticos**. Na dúvida, leia o arquivo TS correspondente e copie o comportamento, inclusive as esquisitices (documente-as num comentário e num teste).

Go 1.22 (`go.mod` com `go 1.22`; nada de recursos mais novos). Código, identificadores e mensagens de erro em inglês; documentação em português.

## Layout

```
cmd/server/main.go        composition root (config → pool → repositories → services → ServeMux)
cmd/migrate/main.go       aplica as migrations embutidas em DATABASE_URL
internal/config           port de src/config.ts
internal/domain           entidades, enums e contratos de resposta (types.ts + contracts.ts)
internal/apperr           erros tipados com status HTTP (shared/errors.ts) + mapeamento do handler global
internal/timeutil         port integral de shared/time.ts (fuso America/Sao_Paulo)
internal/holidaycal       port de shared/holiday-calendar.ts
internal/clock            interface Clock (System, Fixed, Fake)
internal/ids              UUID v4 (crypto.randomUUID)
internal/database         pgxpool, DBTX/DB, WithTx, runner de migrations + migrations/*.sql embutidas
internal/testutil         banco de integração por pacote, ResetDB, factories, MustTime, Ptr
internal/<domínio>/       um pacote por domínio: users, auth, worklogs, history, files, holidays
```

Cada domínio segue o fluxo fixo **handler → service → repository → SQL parametrizado**:

```
internal/worklogs/
  repository.go          SQL do domínio (colunas listadas, $1..$n, nunca concatenar valores)
  repository_test.go     integração (testutil.NewDB)
  service.go             regra de negócio; recebe dependências por construtor
  service_test.go        unitário (fakes) e/ou integração
  handler.go             adaptador net/http (quando a camada HTTP existir)
```

Sem ORM, sem container de DI, sem variáveis globais de estado. Injeção explícita por construtor (`NewService(repo, clock, ...)`). O `cmd/server` é o único lugar que conhece todas as peças.

## Repositories

- O repository guarda um `database.DB` (satisfeito por `*pgxpool.Pool` **e** `pgx.Tx`). Para consultas, use a interface menor `database.DBTX` nos helpers privados.
- Métodos que no TS abrem `BEGIN` usam `database.WithTx(ctx, r.db, func(tx pgx.Tx) error { ... })`. Se `r.db` já for uma transação, isso vira um SAVEPOINT automaticamente.
- Métodos que no TS aceitam `client: DatabaseClient = this.pool` viram helpers privados que recebem `db database.DBTX`, ou o chamador usa `repo.WithDB(tx)` para obter uma cópia do repository presa à transação.
- Sempre `context.Context` como primeiro parâmetro.
- **DATE e TIME saem como texto**: selecione `work_start_date::text`, `standard_entry_time::text` (resulta `"2026-07-01"` e `"08:00:00"`, exatamente o que o node-postgres devolvia). Ao gravar, passe a string e faça cast no SQL (`$8::date`, `$10::time`).
- **TIMESTAMPTZ**: escaneie em `time.Time`/`*time.Time` e passe por `domain.TruncateMillis` / `TruncateMillisPtr` (o TS só tinha milissegundos; sem isso contas de minuto podem divergir).
- `work_days` é `VARCHAR` separado por vírgula: leia com `domain.NormalizeWorkDays(*string)`, grave com `domain.JoinWorkDays`. Respeite a diferença do TS: `createUser` grava `''`, `saveUser` grava `NULL` quando vazio.
- Violação de unicidade: `apperr.IsUniqueViolation(err)` → converta para `apperr.Conflict("...")` com a mesma mensagem do TS quando o TS faz isso; caso contrário deixe subir (o handler global devolve 409 genérico).
- Nenhum `SELECT *`. Nenhuma concatenação de valores no SQL. Identificadores dinâmicos só com `pgx.Identifier{...}.Sanitize()`.

## Services

- Recebem repositories (de preferência por interfaces pequenas declaradas no próprio pacote do service, para permitir fakes), `clock.Clock`, `*time.Location` (use `timeutil.SaoPaulo`) e `holidaycal.Source` quando calculam carga.
- **Nunca chamem `time.Now()`**: usem `s.clock.Now()`. Em produção `clock.System{}`; em testes `clock.Fixed(t)` ou `clock.NewFake(t)` (`Set`, `Advance`).
- Toda conta de data/hora passa por `internal/timeutil`. Nada de `time.Date(..., loc)` solto para achar meia-noite: use `timeutil.LocalDateStart`, `LocalDateOf`, `AddDays`, `EachDate` etc.
- Use `holidaycal.Empty` / `holidaycal.NoHolidays` explicitamente quando não há feriados (`EffectiveWorkload` exige um calendário).
- Erros de negócio: retornem `*apperr.Error` com a mensagem idêntica ao TS (`apperr.Validation("limit must be between 1 and 90")`). Para erros inesperados, envolva com `fmt.Errorf("contexto: %w", err)`.
- Mapas retornados por `timeutil` (`ClosedMinutesByDate`, `GroupLogsByEntryDate`) não têm ordem: ordene as chaves quando a ordem importar (o TS ordena explicitamente nesses pontos).

## Erros e HTTP

| Construtor | Status | Code |
|---|---|---|
| `apperr.Validation(msg)` | 400 | VALIDATION_ERROR |
| `apperr.InvalidCredentials()` | 401 | INVALID_CREDENTIALS (`Invalid email or password`) |
| `apperr.Unauthorized()` / `UnauthorizedWithMessage(msg)` | 401 | UNAUTHORIZED (`Authentication is required`) |
| `apperr.Forbidden()` / `ForbiddenWithMessage(msg)` | 403 | FORBIDDEN (`You do not have permission to perform this operation`) |
| `apperr.NotFound(msg)` | 404 | NOT_FOUND |
| `apperr.Conflict(msg)` | 409 | CONFLICT |
| `apperr.RefreshTokenReuse()` | 401 | REFRESH_TOKEN_REUSE |
| `apperr.ExternalService(msg)` | 502 | EXTERNAL_SERVICE_ERROR |

O handler HTTP converte qualquer erro com `apperr.HTTPStatusAndMessage(err)`: `*apperr.Error` → seu status/mensagem; unique violation → 409 `The operation conflicts with existing data.`; resto → 500 `An unexpected error occurred` (e loga). Validação de request (400, mensagens do Ajv) e upload grande (413, `apperr.MessageFileTooLarge`) são decididos na camada HTTP.

Resposta: `domain.OK(message, data)` ou `domain.Fail(message)`, serializados **sempre** com `domain.MarshalJSON` (não escapa `<>&` e não põe `\n` no fim, como `JSON.stringify`).

## JSON e contratos

- Structs de resposta ficam em `internal/domain/contracts.go` (ou no pacote do domínio, se forem só dele) com tags `json:"camelCase"` idênticas ao TS.
- A ordem dos campos na struct = ordem do literal de objeto que o service TS monta (o `JSON.stringify` preserva a ordem de inserção).
- Campo anulável = ponteiro (`*string`, `*int`, `*HolidayDayResponse`) → sai `null`. Não use `omitempty` em campos que o TS sempre envia.
- Listas nunca `nil`: inicialize com `[]T{}` / `make([]T, 0, n)` para sair `[]` e não `null`.
- Instantes em resposta são `string`: `domain.ISO(t)` / `domain.ISOPtr(p)` produzem exatamente `toISOString()` (`2026-07-14T11:30:00.000Z`, UTC, milissegundos truncados). Datas civis são strings `YYYY-MM-DD`.

## Testes

TDD: escreva o teste primeiro. Correção de cálculo, permissão ou autenticação exige teste de caracterização portado de `backend/tests/*.test.ts` (mantenha o nome do caso em inglês no nome do teste ou subteste).

- Nomes: `TestServiceName_Behaviour` ou `TestBehaviour`, tabelas com `t.Run(caso.name, ...)`. Prefira tabelas (`[]struct{...}`) para variações.
- **Unitários**: sem banco, rodam sempre. Use fakes simples implementando as interfaces do service e `clock.Fixed`.
- **Integração**: `db := testutil.NewDB(t)` no começo do teste. Sem `TEST_DATABASE_URL` o teste é pulado (`t.Skip`). Cada pacote ganha um banco próprio (`<base>_<pacote>_<hash>`), recriado e migrado uma vez por execução, e `NewDB` trunca todas as tabelas (menos `app_schema_migrations`) antes de devolver o pool. Por isso pacotes rodam em paralelo com segurança, mas **testes do mesmo pacote que usam banco não podem chamar `t.Parallel()`**. Não feche o pool.
- Factories: `testutil.InsertUser(t, db, testutil.ScheduledUser())` (ADMIN raiz, seg–sex 08:00–17:00, almoço 60 → 480 min, `workStartDate` 2026-07-01) ou `testutil.UnscheduledUser()` (conta recém-criada). Ajuste os campos de `UserParams` antes de inserir. `testutil.InsertWorkLog(t, db, testutil.WorkLogParams{...})` (sem `CloseReason` e com `ExitAt` → `EXIT`). Senha padrão `testutil.DefaultPassword`.
- `testutil.MustTime("2026-07-14T15:00:00Z")` e `testutil.Ptr(v)` para montar valores.

### Comandos

```bash
cd backend-go
go vet ./...                       # ou: make vet
go test ./...                      # unitários (integração é pulada sem a variável)
TEST_DATABASE_URL='postgresql://postgres:postgres@127.0.0.1:55432/controle_horas_test?sslmode=disable' go test -count=1 ./...
go test ./internal/timeutil -run 'TestClosedMinutesByDate/DST' -v   # um caso isolado
make lint                          # go vet + staticcheck (staticcheck.conf desliga ST1005: mensagens copiadas do TS)
make test | make test-integration TEST_DATABASE_URL=... | make build | make check
```

Nunca use as portas 5432/5433 para testes (outros projetos).

## Migrations

`internal/database/migrations/V<n>__descricao.sql` são cópias byte a byte de `backend/src/database/migrations/`. O runner (`database.Migrate`) é compatível com o do TS: mesma tabela `app_schema_migrations` (version, description, checksum SHA-256 com CRLF→LF, source, applied_at), mesmo lock `pg_advisory_lock(hashtext('controle_horas_schema_migrations'))`, uma transação por migration, adoção de histórico Flyway. A coluna `source` recebe `go` (o TS grava `typescript`); nenhum dos runners lê essa coluna. Um banco migrado por um runner é aceito pelo outro. Nunca edite migration aplicada: crie a próxima **nos dois backends**.

## Exemplo mínimo

```go
// internal/worklogs/repository.go
package worklogs

type Repository struct{ db database.DB }

func NewRepository(db database.DB) *Repository { return &Repository{db: db} }

// WithDB binds the repository to a transaction.
func (r *Repository) WithDB(db database.DB) *Repository { return &Repository{db: db} }

const workLogColumns = `id, user_id, entry_at, exit_at, close_reason, created_at, updated_at`

func (r *Repository) FindOpen(ctx context.Context, userID string) (*domain.WorkLog, error) {
	row := r.db.QueryRow(ctx, `SELECT `+workLogColumns+` FROM work_logs WHERE user_id = $1 AND exit_at IS NULL`, userID)
	log, err := scanWorkLog(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return log, err
}

func scanWorkLog(row pgx.Row) (*domain.WorkLog, error) {
	var log domain.WorkLog
	var reason *string
	if err := row.Scan(&log.ID, &log.UserID, &log.EntryAt, &log.ExitAt, &reason, &log.CreatedAt, &log.UpdatedAt); err != nil {
		return nil, err
	}
	if reason != nil {
		value := domain.CloseReason(*reason)
		log.CloseReason = &value
	}
	log.EntryAt, log.ExitAt = domain.TruncateMillis(log.EntryAt), domain.TruncateMillisPtr(log.ExitAt)
	log.CreatedAt, log.UpdatedAt = domain.TruncateMillis(log.CreatedAt), domain.TruncateMillis(log.UpdatedAt)
	return &log, nil
}

// internal/worklogs/service.go
type openFinder interface {
	FindOpen(ctx context.Context, userID string) (*domain.WorkLog, error)
}

type Service struct {
	logs  openFinder
	clock clock.Clock
	loc   *time.Location
}

func NewService(logs openFinder, clk clock.Clock) *Service {
	return &Service{logs: logs, clock: clk, loc: timeutil.SaoPaulo}
}

func (s *Service) Today() string { return timeutil.LocalDateOf(s.clock.Now(), s.loc) }

// internal/worklogs/repository_test.go
func TestRepository_FindOpen(t *testing.T) {
	db := testutil.NewDB(t)
	user := testutil.InsertUser(t, db, testutil.ScheduledUser())
	open := testutil.InsertWorkLog(t, db, testutil.WorkLogParams{UserID: user.ID, EntryAt: testutil.MustTime("2026-07-14T11:00:00Z")})

	found, err := worklogs.NewRepository(db).FindOpen(context.Background(), user.ID)
	if err != nil || found == nil || found.ID != open.ID {
		t.Fatalf("got %+v, %v", found, err)
	}
}
```

## Comportamentos do TS portados de propósito (não "corrigir" sem decisão explícita)

- `Date.UTC` trata anos `0000`–`0099` como `1900`–`1999` (`AddDays("0050-01-01", 1) == "1950-01-02"`); `BrazilianDateTimeToInstant` rejeita esses anos.
- Em dias de início do antigo horário de verão (ex.: 2018-11-04), a meia-noite local não existiu e `LocalDateStart` devolve 23:00 do dia anterior, como no TS.
- Única divergência deliberada: nesse mesmo cenário o `partitionedMinutesByDate` do TS entra em **loop infinito** para intervalos que cruzam essa meia-noite; o Go avança para o primeiro instante real do dia seguinte (todos os minutos continuam contados).
- Minutos são truncados por segmento (`MinutesBetween` com precisão de milissegundo), então um intervalo partido na meia-noite pode perder segundos de cada lado, como no TS.
