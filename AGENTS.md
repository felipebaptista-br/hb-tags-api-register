# AGENTS.md — hb-tags-api-register

Guia para agentes de código neste repositório. Preferir este arquivo + [`docs/API.md`](docs/API.md) ao inventar comportamento. Contrato detalhado das rotas vive em `docs/API.md`; aqui ficam mapa, domínio e regras de trabalho.

## Visão do projeto

- API Go **1.23+**, módulo `github.com/felipebaptista-br/hb-tags-api-register`.
- MVP de pulseiras com QR: gera tags, autentica o responsável, ativa e gerencia pulseiras do dono, resolve o próximo passo do QR e devolve o perfil público de uma pulseira ativada.
- **Fora do escopo deste repo:** checkout/pagamento e o frontend. O client fica no repositório irmão `hb-tags-client`.

## Mapa de pastas

| Caminho | Papel |
| --- | --- |
| `cmd/api` | Entrypoint HTTP (`main`), carrega config, pool, mailer, servidor |
| `cmd/seed` | Seed auxiliar |
| `internal/httpapi` | Rotas, middleware, handlers, CORS, rate limit, timeouts |
| `internal/store` | Acesso a Postgres (pgx) |
| `internal/auth` | JWT HS256, bcrypt de senha e de `access_code` / códigos de e-mail |
| `internal/mailer` | EmailJS (ou log/stub se incompleto) |
| `internal/visibility` | Filtro do perfil público |
| `internal/config` | Validação das variáveis de ambiente |
| `internal/ids` | Alfabeto e validação dos ids de tag (10 chars) |
| `migrations` | SQL versionado (golang-migrate); API **não** migra no boot |
| `docs` | `API.md`, `insomnia.json`, template EmailJS, custos |
| `scripts` | Seed demo e utilitários |
| `Dockerfile` / `render.yaml` | Deploy Docker no Render |
| `.vscode/launch.json` | F5 carrega `.env` e sobe `cmd/api` |

Handlers em `httpapi`; persistência em `store`; sem regra de negócio em `main`.

## Domínio — não reinventar

### Tags

- Status: `GENERATED` → `ACTIVATED` → `LOST` ou `SUSPENDED` (conforme fluxo).
- Id: alfabeto `^[2-9A-HJKMNP-Z]{10}$`. Unicidade reforçada no insert admin (filtra colisões + `ON CONFLICT (id)`); falha → `id_generation_failed`.
- **Não existe coluna `access_code`.** O plaintext sai só na criação admin (e em `access-codes`); o banco guarda `pin_hash`.
- Admin ainda gera `access_code` / `pin_hash` na criação. A **ativação não exige** `access_code`: corpo só com `category_slug` + `profile_data`.
- `user_id` na tag **não é único**: um usuário pode ter N pulseiras.
- Tag `GENERATED` sem dono: `user_id`, `category_id`, `profile_data`, `activated_at` nulos (check constraint).
- Categoria (`category_slug`) só na ativação; PATCH do dono pode trocar depois.
- `batch` (lote admin): opcional; se informado, **não pode reutilizar** nome já existente → `409 conflict`. Sem `batch`, vários POSTs ok.
- Suspend do dono (`POST /api/me/tags/{id}/suspend`) é irreversível **para o dono**. Admin pode reabrir com `POST /api/admin/tags/{id}/reset` (volta a `GENERATED`, zera dono/perfil; mantém `id`/`batch`/`pin_hash`).

### Categorias e `fields_schema`

- Slugs ativos (seed + migrate `000005`): `adult`, `elderly`, `athlete` (**mesmo** schema), `child`, `neurodivergent`, `pet`.
- Formulário do client é dirigido por `GET /api/categories` → `fields_schema.fields`. Grupo `extra` no back permanece `"extra"` (label “Informações Adicionais” só no front).
- Schema ativo **não** inclui `identity.photo_url` / `type: image`, `identity.language` nem `identity.age_range`. `health.allergies` é `required: false`.
- Marca-passo (`has_pacemaker`) em `health.critical_alerts` de adult/elderly/athlete/neurodivergent; **não** em `child`. Em auxílios (`extra.sensory_aids`) ficam óculos/auditivo/prótese — marca-passo não é duplicado ali.
- Datas no payload: `YYYY-MM-DD` (`identity.birth_date` / `extra.birth_date`). Pet: `extra.rabies_vaccine` texto MM/AAAA; `extra.other_vaccines` tipo `medications` (nome = tipo, dose = MM/AAAA).
- Ativação na API: valida slug ativo + `profile_data` objeto JSON (≤ 64 KB). **Não** valida `required`/enums do schema campo a campo. Perfis antigos com keys removidas continuam legíveis.

### Resolve vs público

- `GET /api/tags/{id}/resolve` → sempre `200` com `action`: `activate` | `informations` | `lost` | `suspended` | `not_found`. É a **próxima tela**, não o status cru.
- `GET /api/public/tags/{id}` → perfil só se `ACTIVATED`; caso contrário `404 not_found`. Campos filtrados por `visibility.PublicProfile` (só `public`; mapa `visibility` não sai na resposta).

### Auth e e-mail

- JWT Bearer HS256, claims `sub` / `iat` / `exp`, validade **7 dias**. Admin: header `x-api-key` = `ADMIN_API_KEY` (sem CORS).
- Códigos de e-mail: **6 dígitos**, **15 minutos**, uso único. Novo envio do mesmo `purpose` consome os abertos anteriores.
- Propósitos: `email_verify`, `password_change` (Bearer + senha atual), `password_reset` (forgot/reset públicos, sem senha atual).
- Register: persiste o usuário e depois envia o código. Falha no mail → `500`; a conta pode já existir, mas o challenge **é invalidado** se o envio falhar (não fica código fantasma). Re-register de e-mail não verificado atualiza e reenvia; verificado → `409 email_taken`.
- Reenvio de verificação: `POST /api/auth/verify-email/resend` com `{email}` → `204` opaco (só envia se user existe e não verificado). Preferir este path no client em vez de re-register só para reenviar.
- Reset bem-sucedido → `200 {"token"}` (como verify-email).

### Erros HTTP

Formato único: `{"error":"codigo_curto"}` (sem `message` no wire). Códigos conhecidos: `unauthorized`, `invalid_code`, `invalid_body`, `invalid_query`, `email_taken`, `conflict`, `not_found`, `method_not_allowed`, `rate_limited`, `timeout`, `internal`, `id_generation_failed`, `unavailable`.

Textos de UI em português (default + override por operação): [`docs/ERRORS.md`](docs/ERRORS.md). Prompt do client: [`docs/FRONT_ERRORS_PROMPT.md`](docs/FRONT_ERRORS_PROMPT.md).

Não inventar código novo sem atualizar `docs/API.md`, `docs/ERRORS.md` e os tipos/`apiErrorCodes` do client no mesmo esforço.

## Padrões de código

- Rotas registradas em `internal/httpapi/server.go`. Prefixos reais começam com `/api/...` (exceto `/healthz`).
- CORS: origem exatamente `FRONTEND_ORIGIN`. Leituras públicas + `/api/auth` + `/api/me`. Admin sem CORS.
- Rate limit: 5 rps / burst 20 por IP (exceto `/healthz`). IP = primeiro `X-Forwarded-For` ou remote addr.
- Timeout de request ~10s; QR admin tem prazo longo no middleware (atenção ao `WriteTimeout` do `http.Server`).
- Limites de body: auth **4 KB** (`maxAuthBody`); activate e PATCH `/api/me/tags/{id}` **64 KB** (`maxMeBody`).
- Logs estruturados (`slog`); erros de domínio sensíveis sem stack/SQL na resposta.
- Textos de documentação e mensagens voltadas ao usuário: **português**.

## Variáveis e segredos

Obrigatórias para subir: `DATABASE_URL`, `ADMIN_API_KEY`, `APP_URL`, `FRONTEND_ORIGIN`, `PORT`, `JWT_SECRET` (≥ 32 chars).

EmailJS (envio real): as quatro — `EMAILJS_SERVICE_ID`, `EMAILJS_TEMPLATE_ID`, `EMAILJS_PUBLIC_KEY`, `EMAILJS_PRIVATE_KEY`. Sem as quatro → mailer em modo log (código só no log do processo).

Params do template: `name`, `email`, `subject`, `code`, `message`. No painel EmailJS:

- **To Email** = `{{email}}` (senão o e-mail cai na conta Gmail conectada)
- **Subject** = `{{subject}}`
- Account → Security → permitir API non-browser

**Nunca** commitar `.env`, nem imprimir senha Neon, JWT, private key EmailJS ou `ADMIN_API_KEY` em respostas. `.env.example` sem credenciais reais.

## Migrations

- Arquivos em `migrations/` (`000001_init`, `000002_auth`, `000003_password_reset`, `000004_category_schema_align`, `000005_categories_expand`, …).
- Não alterar migrations já aplicadas em produção; criar versão nova.
- `purpose` em `email_challenge` inclui `password_reset` (migration 3). `000004`/`000005` alinham/expandem `category.fields_schema` (sem migrar `profile_data` legado).
- Local: `make migrate-up` (ou `psql` / binário migrate se `make`/`migrate.exe` falharem no Windows).
- Render: `preDeployCommand` com `/migrate -path /migrations -database "$DATABASE_URL" up` quando o plano permitir.

## Testes e debug local

- `go test ./...`. Integração que grava no banco: exige `TEST_DATABASE_URL`; sem ela, skip.
- F5 / `launch.json` injeta `.env` na subida. **Reiniciar** a API depois de mudar env (F5 congela o env no launch).
- Delve parado em breakpoint congela **toda** a API (healthz inclusive). Remover breakpoints / Continue antes de diagnosticar “timeout infinito”.
- Insomnia: importar `docs/insomnia.json`; `api_key` = `ADMIN_API_KEY`; após login, colar token em `bearer_token`.

## Deploy (Render)

- Web Service, runtime **Docker**, `Dockerfile` na raiz, health `/healthz`.
- **Não** definir `PORT` no Environment (Render injeta).
- Preencher: `DATABASE_URL`, `ADMIN_API_KEY`, `JWT_SECRET`, `APP_URL`, `FRONTEND_ORIGIN`, quatro EmailJS.
- `APP_URL` / `FRONTEND_ORIGIN`: URLs https de produção, sem barra final (ex. `https://hbtags.com.br`).
- DB típico: Neon (preferir host direto sem `-pooler` se for o padrão já usado).

## Frontend irmão (`hb-tags-client`)

Quando o pedido tocar o client:

- Paths da API têm prefixo `/api` (ex. `/api/tags/{id}/resolve`). `NEXT_PUBLIC_API_URL` é a origem da API; o path no `fetch` deve incluir `/api` ou a base já deve terminá-lo de forma consistente — não misturar.
- Ativação: sem campo `access_code`. Corpo `{ category_slug, profile_data }` com keys aninhadas conforme `fields_schema` (ex. `identity.full_name`).
- O form de ativação/edição é **schema-driven** (`fields_schema` da API + Zod/`profile-fields`). Tipos suportados no client: `text`, `textarea`, `image`, `date`, `bool`, `enum`, `enum_multi`, `text_list`, `contacts`, `medications` — não inventar tipo novo sem atualizar client e docs.
- Ao alinhar o client após mudança de categorias: priorizar **fluxo de ativação** das 6 categorias; hotfixes locais (`normalizeCategoryFields`) **não** devem contradizer o schema (ex. não injetar `has_pacemaker` em `child` se a API não manda).
- Datas na UI: `DD/MM/AAAA` → payload `YYYY-MM-DD`. Grupo `extra` → label “Informações Adicionais” só no front.
- Fluxo esqueci senha: `/auth/forgot-password` → `/auth/reset-password` → forgot/reset da API.
- Proxy/`isAuthPath` deve incluir forgot e reset.

## Como trabalhar neste repo

1. Sempre ler este `AGENTS.md` + [`docs/API.md`](docs/API.md) ao receber prompt/pedido; não inventar domínio/contrato.
2. Diff mínimo; seguir padrões existentes (handlers, `writeError` / `writeJSON`, store).
3. Mudança de contrato HTTP → atualizar `docs/API.md` e `docs/insomnia.json` no mesmo esforço. Código de erro novo ou mudança de significado → atualizar `docs/ERRORS.md` (e prompt/tipos do client).
4. Mudança de domínio/categorias/`fields_schema`/regras operacionais relevantes → **atualizar este `AGENTS.md` no mesmo esforço**.
5. Commit / push / PR só com pedido explícito do usuário.
6. Falha de e-mail: ler logs (`register_mail`, `emailjs status 412/403`) e checar painel EmailJS **antes** de alterar código do mailer.
7. Preferir diagnosticar com o terminal/logs da API em execução a “adivinhar” CORS quando o fetch é server-side no Next.
8. Não apagar geração admin de `access_code`/`pin_hash` só porque a ativação não pede mais o código — a menos que o usuário peça remoção completa.

## Referências rápidas

- Rotas e contratos: [`docs/API.md`](docs/API.md)
- Erros (código → PT): [`docs/ERRORS.md`](docs/ERRORS.md)
- Prompt erros no client: [`docs/FRONT_ERRORS_PROMPT.md`](docs/FRONT_ERRORS_PROMPT.md)
- Coleção Insomnia: [`docs/insomnia.json`](docs/insomnia.json)
- Template e-mail: [`docs/emailjs-template.html`](docs/emailjs-template.html)
- Setup local / vars: [`README.md`](README.md)
- Blueprint Render: [`render.yaml`](render.yaml)
