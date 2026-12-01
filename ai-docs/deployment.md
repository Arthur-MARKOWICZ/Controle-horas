# Deploy, backup e rollback

## Produção

Produção roda na VPS da Hostinger (`103.199.187.185`), em `https://controle-de-horas.arthurmlopes.systems`. A VM da Oracle (OCI) não recebe mais deploy.

A VPS é compartilhada com `controle-gastos` e `controle-rotina`. Quem ocupa `80`/`443` é o **Nginx do host** (com Certbot do host): ele termina TLS, envia HSTS e faz proxy para cada app numa porta de loopback. Portas já usadas: gastos `127.0.0.1:3000/8080/5432`, rotina `127.0.0.1:9080/8081/5433`, controle-horas `127.0.0.1:9180`.

O Compose mantém três containers permanentes:

- `nginx`: 32 MiB, publicado só em `127.0.0.1:9180` (HTTP). Serve a SPA e faz proxy da API; confia no `X-Forwarded-For`/`X-Forwarded-Proto` apenas vindos do host ou da rede Docker.
- `backend`: imagem Go Alpine (binário único, bem menor que o Node); mem_limit 256 MiB e pool PostgreSQL máximo 5. O TypeScript Fastify permanece no repositório só para rollback.
- `postgres`: 256 MiB, PostgreSQL 16 com no máximo 20 conexões.

Os logs usam três arquivos rotacionados de 10 MB. Nginx serve a SPA, aplica fallback do React Router, gzip, cache imutável em assets com hash e `no-cache` em `index.html`.

## Secrets do GitHub Actions

| Secret | Uso |
| --- | --- |
| `VPS_HOST`, `VPS_USER`, `VPS_PORT`, `VPS_SSH_KEY` | Acesso SSH à VPS da Hostinger (chave privada dedicada ao deploy). |
| `APP_DOMAIN` | `controle-de-horas.arthurmlopes.systems` (sem `https://`, sem `_`). Define `PUBLIC_APP_URL=https://APP_DOMAIN`. |
| `SMTP_URL`, `SMTP_FROM` | Envio de e-mail (recuperação de senha). |
| `DATABASE_URL` | URL PostgreSQL usada pelo backend, apontando para o host Compose `postgres`. |
| `DB_USERNAME`, `DB_PASSWORD`, `POSTGRES_DB` | Inicialização e backup do PostgreSQL. |
| `JWT_ACCESS_SECRET`, `JWT_REFRESH_SECRET` | Secrets diferentes, cada um com pelo menos 32 bytes. |
| `BACKUP_PASSPHRASE` | Criptografia AES-256 dos dumps. |

Exemplo de `DATABASE_URL`: `postgresql://usuario:senha-percent-encoded@postgres:5432/controle_horas`.

## Pipeline de deploy

1. CI executa lint, typecheck, testes, migrations PostgreSQL, builds web/backend TypeScript, job `backend-go` (vet, test, build) e imagens.
2. O deploy publica imagens imutáveis no GHCR. `BACKEND_IMAGE` é a imagem Go (`backend-go/Dockerfile`, context `backend-go`); o job TypeScript `backend` continua no CI só para rollback.
3. PostgreSQL é iniciado sem alterar o volume existente.
4. `pg_dump -Fc` é transmitido por SSH ao runner.
5. `pg_restore --list` valida o dump.
6. O dump é criptografado com AES-256/PBKDF2 e guardado como artefato privado por 14 dias.
7. O backend executa `docker compose -f docker-compose.prod.yml run --rm backend migrate` (binário `migrate` da imagem Go; nunca `npm run migrate` na imagem de produção).
8. O Compose atualiza os serviços e aguarda `/ready` em `http://127.0.0.1:9180`. O workflow nunca mexe no Nginx do host.

Qualquer falha no backup interrompe o deploy. O workflow `backup.yml` repete o processo mensalmente, no dia 1 às 06:00 UTC.

## Verificação manual

```bash
cd ~/controle-horas
docker compose -f docker-compose.prod.yml ps
docker compose -f docker-compose.prod.yml logs --tail=100 postgres backend nginx
curl --fail http://127.0.0.1:9180/ready
curl --fail https://controle-de-horas.arthurmlopes.systems/ready
sudo nginx -t && sudo certbot certificates
docker stats --no-stream
```

Não execute `docker compose down -v` em produção.

## Cutover e rollback

V12 é aditiva; usuários, hashes BCrypt, UUIDs e registros permanecem compatíveis. Antes do primeiro cutover, execute o smoke test completo: cadastro, login, configuração, entrada, pausa/almoço, retomada, saída, histórico, banco, exportação, importação e gestão de usuários.

Se readiness, smoke ou consumo falhar, volte a imagem anterior do GHCR (`BACKEND_IMAGE` apontando para o digest/tag publicado antes) e suba o Compose de novo com o **mesmo volume PostgreSQL**. Sessões JWT continuam válidas enquanto `JWT_ACCESS_SECRET` e `JWT_REFRESH_SECRET` não mudarem — não os rodeie no rollback. Só haverá relogin se esses secrets forem alterados. O Fastify em `backend/` permanece no repositório para um rollback de código, mas a imagem publicada em produção é a Go.

## HTTPS

`COOKIE_SECURE=true`: o cookie de refresh só trafega por HTTPS. O TLS é instalado **uma vez** no Nginx do host, a partir da sua máquina:

```bash
scp -r infra/nginx root@103.199.187.185:/root/controle-horas-nginx
ssh root@103.199.187.185 '/root/controle-horas-nginx/install-https.sh controle-de-horas.arthurmlopes.systems <EMAIL>'
```

O script cria só `/etc/nginx/sites-enabled/controle-horas.conf`, emite o certificado pelo desafio HTTP, ativa o redirecionamento 308 e o proxy para `127.0.0.1:9180`, instala o hook de reload e roda `certbot renew --dry-run`. Os sites dos outros apps não são tocados; em caso de falha, ele restaura a configuração anterior. A renovação fica com o timer do Certbot do host.

## Primeira subida na Hostinger (migração da OCI)

1. **VPS**: já tem Docker, o usuário `deploy` (grupo `docker`) e o firewall da Hostinger com 22, 80 e 443. Os `VPS_*` usam uma chave própria (`github-actions-controle-horas`) no `authorized_keys` do `deploy`.
2. **DNS**: registro `A` `controle-de-horas` → `103.199.187.185` (já criado).
3. **Secrets**: cadastre os da tabela acima. Reaproveitar `JWT_*`, `DB_*` e `POSTGRES_DB` da OCI evita relogin e facilita o restore. Mantenha os `OCI_VM_*` até a migração do banco.
4. **Deploy na Hostinger**: push na `main` (ou `workflow_dispatch` de `Deploy production stack`). Sobe um banco vazio, aplica as migrations e publica em `127.0.0.1:9180`.
5. **Migração do banco**: rode `Migrate database from OCI` (`workflow_dispatch`, digitando `migrate`). Ele para `nginx` e `backend` na OCI (congela as gravações), faz `pg_dump`, guarda o dump criptografado como artefato por 90 dias, restaura na VPS com `pg_restore --clean`, reaplica as migrations e confere `/ready`. Se falhar, religa a OCI.
6. **HTTPS**: rode o `install-https.sh` (seção acima).
7. **Smoke test** em `https://APP_DOMAIN`: login com usuário existente, histórico, registro de ponto.
8. **Desligar a OCI** só depois de alguns dias estável. Depois, apague `migrate-from-oci.yml` e os secrets `OCI_VM_*`. Apps mobile antigos apontam para o IP da OCI e param de funcionar quando ela sair do ar: gere novos builds com `EXPO_PUBLIC_API_BASE_URL=https://APP_DOMAIN`.
