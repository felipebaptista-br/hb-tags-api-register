# API das pulseiras QR

Guia das rotas, do modelo e das regras desta API. Para subir o projeto, migrar e rodar os testes, use o [README](../README.md).

A API gera tags, devolve os QR Codes em JPG, autentica o responsável (cadastro, e-mail, login), ativa e gerencia pulseiras do dono, e devolve o perfil público de uma pulseira ativada. Checkout e o frontend em si não estão aqui.

A URL impressa no QR é `APP_URL/{id}`. Em produção isso é `https://hbtags.com.br/{id}`. Essa página não é servida aqui. Quem lê o QR chama esta API a partir dela.

## Modelo

Três tabelas, definidas em `migrations/000001_init.up.sql`. O seed/migrate cria as categorias `adult`, `elderly`, `athlete` (mesmo `fields_schema`), `child`, `neurodivergent` e `pet`.

### user

Conta de quem cadastra a pulseira. A tabela se chama `"user"` porque `user` é palavra reservada no PostgreSQL.

| Coluna | Tipo | Regra |
| --- | --- | --- |
| `id` | uuid | gerado pelo banco |
| `name` | varchar(120) | obrigatório |
| `email` | varchar(254) | obrigatório e único |
| `phone` | varchar(20) | opcional, formato E.164 |
| `consent_at` | timestamptz | consentimento, quando existir |
| `created_at` | timestamptz | padrão `now()` |

`POST /api/auth/register` devolve só `id` e `email`. Nenhuma rota devolve telefone, senha ou consentimento.

### category

Formulário de um tipo de pulseira.

| Coluna | Tipo | Regra |
| --- | --- | --- |
| `id` | uuid | gerado pelo banco |
| `slug` | varchar(40) | único: `adult`, `elderly`, `athlete`, `child`, `neurodivergent`, `pet` |
| `name` | varchar(80) | obrigatório |
| `fields_schema` | jsonb | objeto ou nulo. Descreve os campos do perfil |
| `active` | boolean | padrão `true`. Só as ativas aparecem em `GET /api/categories` |

### tag

A pulseira. O `id` vai impresso no QR.

| Coluna | Tipo | Regra |
| --- | --- | --- |
| `id` | varchar(10) | chave primária. Casa com `^[2-9A-HJKMNP-Z]{10}$` |
| `status` | enum | `GENERATED`, `ACTIVATED`, `LOST` ou `SUSPENDED`. Padrão `GENERATED` |
| `batch` | varchar(50) | lote de impressão, opcional |
| `pin_hash` | varchar(255) | nulo até existir ativação. Nunca sai na API |
| `user_id` | uuid | referência a `"user"`, opcional |
| `category_id` | uuid | referência a `category`, opcional |
| `profile_data` | jsonb | objeto ou nulo. Dados de quem usa a pulseira |
| `activated_at` | timestamptz | opcional |
| `created_at` | timestamptz | padrão `now()` |

O alfabeto do `id` é `23456789ABCDEFGHJKMNPQRSTUVWXYZ` (31 símbolos). Ficam de fora `0`, `1`, `I`, `L` e `O`, para não confundir na impressão.

Status e o que o banco exige:

- `GENERATED`: `user_id`, `category_id`, `profile_data` e `activated_at` são nulos. É o estado em que a tag nasce.
- `ACTIVATED`: `user_id`, `category_id` e `profile_data` são obrigatórios.
- `LOST` e `SUSPENDED`: sem exigência extra nesta versão.

## Regras comuns

Respostas de sucesso e de erro são `application/json`, com duas exceções: `GET /api/admin/tags?format=csv` devolve `text/csv`, e `/api/admin/tags/qrs` devolve `application/zip` quando dá certo. O erro dessas rotas continua JSON, antes do arquivo começar.

Erro:

```json
{"error":"codigo_curto"}
```

Não há detalhe interno (SQL, stack, corpo do perfil) nem campo `message`. Textos de UI em português vivem no client; catálogo oficial chave → texto (com overrides por operação): [`ERRORS.md`](ERRORS.md). Prompt para aplicar no front: [`FRONT_ERRORS_PROMPT.md`](FRONT_ERRORS_PROMPT.md).

| Código | HTTP | Quando |
| --- | --- | --- |
| `unauthorized` | 401 | `x-api-key` inválida, JWT ausente/inválido, login ou senha atual errados |
| `invalid_code` | 401 | código de e-mail inválido ou expirado |
| `invalid_body` | 400 | JSON inválido, campos fora da regra, `quantity`/`batch` inválidos |
| `invalid_query` | 400 | `limit`, `offset`, `batch` ou `format` inválidos na listagem |
| `email_taken` | 409 | e-mail já cadastrado |
| `conflict` | 409 | estado da tag não permite a operação (já ativada, não é dono, etc.) ou `batch` admin já existente |
| `not_found` | 404 | rota desconhecida, tag do dono inexistente, ou pública que não está `ACTIVATED` |
| `method_not_allowed` | 405 | método HTTP que a rota não aceita |
| `rate_limited` | 429 | mais requisições do que o limite do IP |
| `timeout` | 503 | a requisição passou de 10s. Em `/api/admin/tags/qrs`, o prazo é 3 minutos |
| `internal` | 500 | falha interna ou panic |
| `id_generation_failed` | 500 | não foi possível gerar ids únicos para o lote |
| `unavailable` | 503 | `GET /healthz` e o banco não responde ao ping |

Toda resposta leva `X-Request-ID`. Se o cliente enviar um id com até 128 caracteres (letras, números, `-` e `_`), ele é reutilizado. Caso contrário a API gera outro.

O limite é 5 requisições por segundo por IP, com rajada de 20. Vale para todas as rotas exceto `GET /healthz`. O IP é o primeiro valor de `X-Forwarded-For` ou, se o header não vier, o endereço da conexão. Excesso: `429 {"error":"rate_limited"}`.

CORS em rotas públicas de leitura (`resolve`, `public/tags`, `categories`) e nas rotas `/api/auth` e `/api/me` (GET, POST, PATCH). `Access-Control-Allow-Origin` é exatamente `FRONTEND_ORIGIN`. Headers: `Content-Type`, `X-Request-ID`, `Authorization`. `OPTIONS` responde `204`. Admin não tem CORS.

Sessão do responsável: JWT HS256 no header `Authorization: Bearer <token>`. Claims: `sub` (id do usuário), `iat` e `exp`. Validade 7 dias. Token ausente, malformado, com assinatura inválida ou expirado: `401 {"error":"unauthorized"}`.

E-mails de código saem pelo EmailJS (`EMAILJS_SERVICE_ID`, `EMAILJS_TEMPLATE_ID`, `EMAILJS_PUBLIC_KEY`, `EMAILJS_PRIVATE_KEY`). Sem as quatro vars, a API só registra o código no log. O código tem 6 dígitos, vale 15 minutos e é de uso único. Um novo envio do mesmo propósito marca os códigos abertos anteriores como usados.

## Rotas

| Método | Caminho | Auth | Ação |
| --- | --- | --- | --- |
| POST | `/api/admin/tags` | `x-api-key` | Cria tags `GENERATED` e devolve o `access_code` |
| POST | `/api/admin/tags/access-codes` | `x-api-key` | Gera `access_code` para tags antigas sem `pin_hash` |
| POST | `/api/admin/tags/{id}/reset` | `x-api-key` | Zera dono/perfil e volta a tag a `GENERATED` |
| GET | `/api/admin/tags` | `x-api-key` | Lista tags em JSON ou CSV |
| POST | `/api/admin/tags/qrs` | `x-api-key` | Cria tags e devolve um ZIP de QR |
| GET | `/api/admin/tags/qrs` | `x-api-key` | Exporta o ZIP das tags ainda `GENERATED` |
| POST | `/api/auth/register` | nenhuma | Cria a conta e envia o código de e-mail |
| POST | `/api/auth/verify-email/resend` | nenhuma | Reenvia o código de verificação (opaco) |
| POST | `/api/auth/verify-email` | nenhuma | Confirma o e-mail e devolve o JWT |
| POST | `/api/auth/login` | nenhuma | Entra com e-mail e senha |
| POST | `/api/auth/password/forgot` | nenhuma | Envia o código para redefinir a senha |
| POST | `/api/auth/password/reset` | nenhuma | Redefine a senha com o código e devolve o JWT |
| POST | `/api/auth/password/change-request` | Bearer | Envia o código de troca de senha |
| POST | `/api/auth/password/change` | Bearer | Troca a senha |
| GET | `/api/me/tags` | Bearer | Lista as pulseiras do dono |
| GET | `/api/me/tags/{id}` | Bearer | Detalhe de uma pulseira do dono |
| PATCH | `/api/me/tags/{id}` | Bearer | Atualiza categoria e/ou perfil |
| POST | `/api/me/tags/{id}/activate` | Bearer | Ativa uma pulseira `GENERATED` |
| POST | `/api/me/tags/{id}/suspend` | Bearer | Suspende uma pulseira `ACTIVATED` |
| GET | `/api/tags/{id}/resolve` | nenhuma | Diz o próximo passo do QR |
| GET | `/api/public/tags/{id}` | nenhuma | Perfil público de uma pulseira ativada |
| GET | `/api/categories` | nenhuma | Lista categorias ativas |
| GET | `/healthz` | nenhuma | Ping do banco |

`OPTIONS` nas rotas com CORS responde `204` e não executa a ação. Método que a rota não aceita: `405 {"error":"method_not_allowed"}`. Nas rotas admin, chave inválida responde `401` antes da checagem de método.

### POST /api/admin/tags

Cria tags com status `GENERATED`. Exige o header `x-api-key` igual a `ADMIN_API_KEY`. Sem chave válida: `401 {"error":"unauthorized"}`, mesmo que o método seja outro.

Corpo JSON, no máximo 4 KB:

```json
{"quantity":2,"batch":"lote-2026-10"}
```

- `quantity`: inteiro de 1 a 1000. Se o campo não vier, vale 1.
- `batch`: texto de 1 a 50 caracteres. Se não vier, a resposta traz `"batch": null`. Reutilizar um nome de lote que já exista em qualquer tag: `409 {"error":"conflict"}`. Sem `batch`, vários POSTs seguidos são permitidos.

`{}` cria uma tag sem lote. Corpo vazio, JSON inválido, quantidade fora da faixa ou lote inválido: `400 {"error":"invalid_body"}`.

`201`:

```json
{
  "count": 2,
  "batch": "lote-2026-10",
  "tags": [
    {
      "id": "23456789AB",
      "status": "GENERATED",
      "url": "https://hbtags.com.br/23456789AB",
      "access_code": "A3K7MNPQ"
    }
  ]
}
```

`url` é `APP_URL` + `/` + `id`. O `id` sai do alfabeto acima e é único (`PRIMARY KEY`). Candidatos que já existem no banco são descartados antes do insert; corrida entre requests cai em `ON CONFLICT (id) DO NOTHING` e nova tentativa. Cada tag nasce com um `access_code` de 8 caracteres (mesmo alfabeto), gravado só como `pin_hash`. O plaintext sai nesta resposta e não volta depois. A inserção repete até completar a quantidade, no máximo 5 vezes. Se não completar: `500 {"error":"id_generation_failed"}`. A resposta nunca traz o mesmo `id` duas vezes.

### POST /api/admin/tags/access-codes

Gera `access_code` para tags `GENERATED` sem `pin_hash` (lotes antigos). Mesma autenticação admin. Corpo opcional `{"batch":"lote-2026-10"}`. `200` com o mesmo formato de tags + `access_code`.

### POST /api/admin/tags/{id}/reset

Apaga os dados da pulseira e devolve o status a `GENERATED` para reativação. Mesma autenticação admin. Só `POST`. Sem corpo.

Zera `user_id`, `category_id`, `profile_data` e `activated_at`. Mantém `id`, `batch`, `pin_hash` e `created_at`. Aceita `ACTIVATED`, `LOST` e `SUSPENDED`.

`200`:

```json
{
  "id": "23456789AB",
  "status": "GENERATED",
  "batch": "lote-2026-10",
  "url": "https://hbtags.com.br/23456789AB"
}
```

Id fora do alfabeto ou inexistente: `404 {"error":"not_found"}`. Já `GENERATED`: `409 {"error":"conflict"}`.

### GET /api/admin/tags

Lista tags do admin. Mesma autenticação do POST. Não devolve `profile_data`, `pin_hash` nem `user_id`.

Query:

| Parâmetro | Regra |
| --- | --- |
| `batch` | opcional. Vazio ou ausente lista todas. Acima de 50 caracteres: 400 |
| `limit` | padrão 50, máximo 200, mínimo 1 |
| `offset` | padrão 0, mínimo 0 |
| `format` | vazio ou `json` devolve JSON. `csv` devolve CSV. Outro valor: 400 |

`200` JSON:

```json
{
  "tags": [
    {
      "id": "23456789AB",
      "status": "GENERATED",
      "batch": "lote-2026-10",
      "url": "https://hbtags.com.br/23456789AB"
    }
  ],
  "limit": 50,
  "offset": 0
}
```

`format=csv` usa `text/csv; charset=utf-8`, com a mesma paginação:

```csv
id,status,batch,url
23456789AB,GENERATED,lote-2026-10,https://hbtags.com.br/23456789AB
```

Query inválida: `400 {"error":"invalid_query"}`.

### POST /api/admin/tags/qrs

Gera tags e devolve um ZIP com um JPG por id. Mesma autenticação do POST de tags. O corpo é o mesmo, com uma diferença: `quantity` ausente vale **1000**, não 1. Continua de 1 a 1000. `batch` continua opcional, de 1 a 50 caracteres; nome já existente → `409 {"error":"conflict"}`. `{}` grava 1000 tags.

Sucesso é `200` com `Content-Type: application/zip` e `Content-Disposition: attachment`. O arquivo se chama `tags-qrs.zip`, ou `tags-{batch}.zip` quando o lote vem no corpo. Dentro há um `{id}.jpg` por tag. Cada imagem é o QR de `APP_URL/{id}`, 512 px, correção de erro média, JPEG qualidade 95. As linhas ficam `GENERATED`.

Erro de validação: `400 {"error":"invalid_body"}`. Falha ao completar os ids: `500 {"error":"id_generation_failed"}`. O erro sai em JSON, antes de qualquer byte do ZIP.

POST e GET desta rota podem levar até 3 minutos. As outras rotas continuam em 10 segundos.

### GET /api/admin/tags/qrs

Exporta o ZIP das tags ainda `GENERATED`, para envio ao fornecedor. `ACTIVATED`, `LOST` e `SUSPENDED` ficam de fora. Mesma autenticação e o mesmo formato de arquivo do POST.

| Parâmetro | Regra |
| --- | --- |
| `batch` | opcional. Vazio ou ausente lista todas as `GENERATED`. Acima de 50 caracteres: 400 |
| `limit` | padrão 1000, máximo 1000, mínimo 1 |
| `offset` | padrão 0, mínimo 0 |

Query inválida: `400 {"error":"invalid_query"}`. Página sem tags: `200` com um ZIP sem entradas.

### POST /api/auth/register

Cria a conta do responsável e envia o código de verificação (`email_verify`). Sem autenticação. Só `POST`. Não devolve JWT: o login só passa depois de `POST /api/auth/verify-email`.

Corpo JSON, no máximo 4 KB. Um segundo valor JSON depois do objeto é `invalid_body`.

```json
{
  "name": "Maria Demo",
  "email": "maria@exemplo.com",
  "password": "senha-longa",
  "consent": true,
  "phone": "+5511999999999"
}
```

| Campo | Regra |
| --- | --- |
| `name` | obrigatório depois do trim. De 1 a 120 caracteres |
| `email` | obrigatório. A API grava em minúsculas, no máximo 254 caracteres, no formato `local@dominio.tld` |
| `password` | de 8 a 72 caracteres (contados em runas, não em bytes) |
| `consent` | tem de ser `true`. Grava `consent_at` |
| `phone` | opcional. Ausente, `null` ou string vazia ficam nulos. Se vier, E.164: `+`, primeiro dígito de 1 a 9, e mais 6 a 14 dígitos |

Campo fora da regra, JSON inválido ou corpo acima de 4 KB: `400 {"error":"invalid_body"}`.

`201`:

```json
{"id":"7c9e6679-7425-40de-944b-e07fc1f90ae7","email":"maria@exemplo.com"}
```

A senha fica só como hash. A resposta não traz telefone, nome nem o código.

Se o e-mail já existe e ainda não foi verificado, a API atualiza nome, telefone, senha e consentimento e envia um código novo. A resposta continua `201` com o mesmo `id`. Se o e-mail já foi verificado: `409 {"error":"email_taken"}`. Falha ao gravar ou ao enviar o e-mail: `500 {"error":"internal"}`. A conta pode já estar gravada quando o envio falha; o código de e-mail **só permanece válido se o envio saiu** (falha no mail invalida o challenge recém-criado).

### POST /api/auth/verify-email/resend

Reenvia o código `email_verify` sem exigir senha. Sem autenticação. Só `POST`. Resposta **opaca** (não revela se a conta existe).

Corpo JSON, no máximo 4 KB:

```json
{"email":"maria@exemplo.com"}
```

E-mail fora do formato ou com mais de 254 caracteres: `400 {"error":"invalid_body"}`.

Sucesso: `204` sem corpo. Conta inexistente ou já verificada: também `204`, **sem** e-mail. Conta não verificada: invalida códigos abertos do mesmo propósito, grava um novo e envia; o código anterior deixa de valer. Falha ao enviar: `500 {"error":"internal"}` e o challenge novo não fica aberto.

### POST /api/auth/verify-email

Confirma o e-mail e devolve a sessão. Sem autenticação. Só `POST`. O código conferido é o de propósito `email_verify`.

Corpo JSON, no máximo 4 KB:

```json
{"email":"maria@exemplo.com","code":"123456"}
```

`email` segue a mesma regra do cadastro. `code` tem 6 caracteres depois do trim. Fora disso: `400 {"error":"invalid_body"}`.

`200`:

```json
{"token":"<jwt>"}
```

O token é o JWT descrito nas regras comuns. A API marca `email_verified_at` e consome o código. Um segundo uso do mesmo código falha.

E-mail inexistente, código errado ou expirado: `401 {"error":"invalid_code"}`. A resposta não diz qual dos três foi.

### POST /api/auth/login

Entra com e-mail e senha. Sem autenticação. Só `POST`. Exige e-mail já verificado.

Corpo JSON, no máximo 4 KB:

```json
{"email":"maria@exemplo.com","password":"senha-longa"}
```

E-mail fora do formato ou senha vazia: `400 {"error":"invalid_body"}`.

`200`:

```json
{"token":"<jwt>"}
```

E-mail inexistente, e-mail ainda não verificado ou senha errada: `401 {"error":"unauthorized"}`. A resposta não distingue os três casos.

### POST /api/auth/password/forgot

Pede o código de redefinição (`password_reset`) sem login. Sem autenticação. Só `POST`. Não revela se a conta existe.

Corpo JSON, no máximo 4 KB:

```json
{"email":"maria@exemplo.com"}
```

E-mail fora do formato ou com mais de 254 caracteres: `400 {"error":"invalid_body"}`.

`204` sem corpo. Conta inexistente ou ainda sem e-mail confirmado também responde `204` e não envia código. Conta confirmada recebe um código de 6 dígitos, válido por 15 minutos. Um novo pedido do mesmo propósito consome os códigos de redefinição ainda abertos. Falha ao gravar ou ao enviar: `500 {"error":"internal"}`.

### POST /api/auth/password/reset

Grava a senha nova e devolve a sessão. Sem autenticação. Só `POST`. Não pede a senha atual. Consome o código `password_reset`.

Corpo JSON, no máximo 4 KB:

```json
{
  "email": "maria@exemplo.com",
  "code": "123456",
  "new_password": "senha-nova-longa"
}
```

`code` tem 6 caracteres depois do trim. `new_password` segue a mesma faixa do cadastro (8 a 72 caracteres). Fora disso: `400 {"error":"invalid_body"}`.

`200`:

```json
{"token":"<jwt>"}
```

E-mail inexistente, e-mail ainda não verificado, código errado ou expirado: `401 {"error":"invalid_code"}`. A resposta não distingue esses casos. A senha antiga deixa de valer. Os JWT já emitidos continuam válidos até expirar.

### POST /api/auth/password/change-request

Pede o código de troca de senha (`password_change`) para o e-mail da conta do token. Exige Bearer. Só `POST`. Não lê corpo.

`204` sem corpo. O código vale 15 minutos e invalida os códigos de troca ainda abertos. Falha ao gravar ou ao enviar: `500 {"error":"internal"}`.

### POST /api/auth/password/change

Troca a senha da conta do token. Exige Bearer. Só `POST`. Confere a senha atual e o código `password_change`.

Corpo JSON, no máximo 4 KB:

```json
{
  "code": "123456",
  "current_password": "senha-longa",
  "new_password": "senha-nova-longa"
}
```

`code` tem 6 caracteres depois do trim. `new_password` segue a mesma faixa do cadastro (8 a 72 caracteres). Fora disso: `400 {"error":"invalid_body"}`.

Senha atual errada: `401 {"error":"unauthorized"}`. Nesse caso o código não é consumido. Código errado ou expirado: `401 {"error":"invalid_code"}`.

`204` sem corpo. A senha antiga deixa de valer. Os JWT já emitidos continuam válidos até expirar.

### GET /api/me/tags

Lista as pulseiras cujo `user_id` é o `sub` do token. Exige Bearer. Só `GET`. Sem query e sem paginação. A ordem é `created_at` e depois `id`.

`200`:

```json
{
  "tags": [
    {
      "id": "23456789AC",
      "status": "ACTIVATED",
      "batch": "lote-2026-10",
      "url": "https://hbtags.com.br/23456789AC",
      "category": {"slug": "pet", "name": "Pets"},
      "profile": {
        "identity": {"display_name": "Rex"},
        "visibility": {"identity.display_name": "public"}
      },
      "activated_at": "2026-10-01T12:00:00Z"
    }
  ]
}
```

`profile` é o `profile_data` inteiro, inclusive o mapa `visibility`. A filtragem da seção [Visibilidade do perfil](#visibilidade-do-perfil) não se aplica aqui. `category` sai quando a pulseira tem categoria (`slug` e `name`). `profile` sai quando há JSON gravado. `activated_at` sai quando a ativação aconteceu. `batch` é `null` quando a tag não tem lote. Lista vazia: `{"tags":[]}`.

### GET /api/me/tags/{id}

Detalhe de uma pulseira do dono. Exige Bearer. Só `GET`. O corpo é o mesmo objeto de um item da lista, sem o envelope `tags`.

O `id` tem de casar com `^[2-9A-HJKMNP-Z]{10}$`. Fora do formato, inexistente ou de outro dono: `404 {"error":"not_found"}`. A resposta não diz qual dos casos foi.

### PATCH /api/me/tags/{id}

Atualiza categoria e/ou perfil de uma pulseira `ACTIVATED` do dono. Exige Bearer. Só `PATCH`. O `id` fora do formato: `404 {"error":"not_found"}`.

Corpo JSON, no máximo 64 KB. Pelo menos um dos dois campos:

```json
{
  "category_slug": "pet",
  "profile_data": {
    "identity": {"display_name": "Rex"},
    "visibility": {"identity.display_name": "public"}
  }
}
```

| Campo | Regra |
| --- | --- |
| `category_slug` | opcional. Se vier, a categoria precisa existir e estar ativa. Substitui `category_id` |
| `profile_data` | opcional. Se vier, tem de ser um objeto JSON. Substitui `profile_data` por inteiro. Não faz merge |

Os dois ausentes, slug desconhecido ou inativo, ou `profile_data` que não seja objeto: `400 {"error":"invalid_body"}`.

Pulseira de outro dono, inexistente, ou com status diferente de `ACTIVATED`: `409 {"error":"conflict"}`.

`200` devolve a pulseira no mesmo formato do GET, já com os campos novos.

### POST /api/me/tags/{id}/activate

Vincula uma pulseira `GENERATED` sem dono à conta do token. Exige Bearer. Só `POST`. O `id` fora do formato: `404 {"error":"not_found"}`. Não pede `access_code`.

Corpo JSON, no máximo 64 KB. Os dois campos são obrigatórios:

```json
{
  "category_slug": "pet",
  "profile_data": {
    "identity": {"display_name": "Rex"}
  }
}
```

`category_slug` não pode ser vazio e precisa ser uma categoria ativa. `profile_data` tem de ser um objeto JSON. Corpo acima de 64 KB ou fora da regra: `400 {"error":"invalid_body"}`.

Id inexistente ou status diferente de `GENERATED`: `409 {"error":"conflict"}`.

Efeito: `status` passa a `ACTIVATED`, grava `user_id`, `category_id`, `profile_data` e `activated_at`. O `pin_hash` permanece e não sai na resposta.

`200`:

```json
{"id":"23456789AB","status":"ACTIVATED"}
```

### POST /api/me/tags/{id}/suspend

Marca uma pulseira `ACTIVATED` do dono como `SUSPENDED`. Exige Bearer. Só `POST`. Não lê corpo. O `id` fora do formato: `404 {"error":"not_found"}`.

Irreversível para o dono; o admin pode reabrir com `POST /api/admin/tags/{id}/reset`. Outro status, outro dono ou id inexistente: `409 {"error":"conflict"}`.

`200`:

```json
{"id":"23456789AC","status":"SUSPENDED"}
```

### GET /api/tags/{id}/resolve

Sem autenticação. Diz só o próximo passo. Não devolve perfil, dono nem pin. Sempre `200`, inclusive quando o id não existe, e `Cache-Control: no-store`.

| Situação | Corpo |
| --- | --- |
| `GENERATED` | `{"action":"activate"}` |
| `ACTIVATED` | `{"action":"informations"}` |
| `LOST` | `{"action":"lost"}` |
| `SUSPENDED` | `{"action":"suspended"}` |
| id inexistente ou fora do formato | `{"action":"not_found"}` |

Id malformado e id inexistente usam o mesmo status e o mesmo corpo. O malformado nem consulta o banco.

```http
GET /api/tags/23456789AB/resolve
```

### GET /api/public/tags/{id}

Sem autenticação. Só responde tag `ACTIVATED`. Qualquer outro caso (id malformado, inexistente ou outro status) é `404 {"error":"not_found"}`, sem dizer qual dos casos foi. `Cache-Control: no-store`.

`200`:

```json
{
  "id": "23456789AC",
  "category": {"slug": "pet", "name": "Pets"},
  "profile": {
    "identity": {"display_name": "Rex"},
    "contacts": [{"name": "Ana", "phone": "+5511999999999"}]
  }
}
```

`profile` contém só campos com visibilidade efetiva `public`. Não vêm `user_id`, `pin_hash`, dados de `"user"` nem o mapa `visibility`.

### GET /api/categories

Sem autenticação. Lista categorias com `active = true`, ordenadas pelo nome.

`200`:

```json
{
  "categories": [
    {
      "id": "7c9e6679-7425-40de-944b-e07fc1f90ae7",
      "slug": "pet",
      "name": "Pets",
      "fields_schema": {"version": 1, "fields": []}
    }
  ]
}
```

`fields_schema` é o JSON gravado na categoria. Se estiver nulo no banco, a resposta traz `null`. O schema ativo (seed/migrate) **não** inclui `identity.photo_url` / campos `type: "image"`, `identity.language` nem `identity.age_range`. `health.allergies` é opcional (`required: false`). Adultos/idosos/esportistas/neurodivergentes incluem `has_pacemaker` em `health.critical_alerts`; crianças não. Datas (`identity.birth_date` / `extra.birth_date`) usam string `YYYY-MM-DD`. Vacina antirrábica do pet é texto `MM/AAAA` (`extra.rabies_vaccine`); outras vacinas reutilizam o tipo `medications` (`extra.other_vaccines`). A API não valida chaves obrigatórias do schema na ativação: `profile_data` antigo continua legível em `/api/me` e no perfil público filtrado.

### GET /healthz

Sem autenticação e sem rate limit. `200 {"status":"ok"}` se o banco responder ao ping em até 2 segundos. Caso contrário `503 {"error":"unavailable"}`.

## Visibilidade do perfil

Vale só para `GET /api/public/tags/{id}`. Em `/api/me` o perfil sai inteiro, inclusive o mapa `visibility`.

Cada campo do formulário tem uma chave, muitas vezes com ponto: `health.blood_type`, `contacts`, `health.health_plan.card_number`.

A visibilidade efetiva é:

1. `profile_data.visibility[chave]`, se o valor for exatamente `public`, `restricted` ou `private`.
2. Senão, `visibility` do mesmo campo em `fields_schema.fields`.
3. Qualquer outro texto de override é ignorado e vale o schema.

Só entra na resposta o campo cuja visibilidade efetiva é `public` e que tem valor presente. `null` e campo ausente ficam de fora. `false` e `0` entram. `restricted` e `private` nunca saem. Chave que não está no schema também não sai, mesmo que exista no perfil.

A resposta reconstrói o objeto. `health.blood_type` vira `profile.health.blood_type`. Um irmão privado, como `health.health_plan.card_number`, não vem junto. `contacts`, quando público, é copiado inteiro (a lista de contatos é um único campo).

O mapa `visibility` em si não aparece em `profile`. Schema ou perfil ilegível produz `"profile": {}` e a rota continua `200` se a tag estiver `ACTIVATED`.

Exemplo. Schema com `identity.display_name` público, `extra.microchip` restrito e `extra.diagnosis` privado. Perfil:

```json
{
  "identity": {"display_name": "Rex"},
  "extra": {"microchip": "999", "diagnosis": "secreto"},
  "visibility": {"extra.diagnosis": "public"}
}
```

Resposta pública:

```json
{
  "identity": {"display_name": "Rex"},
  "extra": {"diagnosis": "secreto"}
}
```

`microchip` fica de fora. `diagnosis` sai porque o override é `public`.

Quem tem o id da pulseira vê esses campos públicos. Não há login nesse passo.

## Ambiente

A API não sobe se faltar uma destas variáveis, ou se o valor for inválido.

| Variável | Uso |
| --- | --- |
| `DATABASE_URL` | Postgres da API, das migrations e do seed |
| `ADMIN_API_KEY` | valor esperado no header `x-api-key` |
| `APP_URL` | origem da URL do QR (`APP_URL/{id}`), absoluta, `http` ou `https`, sem barra no final |
| `FRONTEND_ORIGIN` | única origem do CORS, sem path |
| `PORT` | porta HTTP, de 1 a 65535 |
| `JWT_SECRET` | segredo HS256 do JWT, mínimo 32 bytes |
| `EMAILJS_SERVICE_ID` | service ID EmailJS |
| `EMAILJS_TEMPLATE_ID` | template ID (params `name`, `email`, `subject`, `code`, `message`; To Email = `{{email}}`, Subject = `{{subject}}`) |
| `EMAILJS_PUBLIC_KEY` | public key EmailJS |
| `EMAILJS_PRIVATE_KEY` | private key (accessToken) server-side |

`TEST_DATABASE_URL` não é necessária para a API. Os testes que gravam no banco a leem e são ignorados se ela não existir.

Custos e alternativas de e-mail: [EMAIL_COSTS.md](EMAIL_COSTS.md).

Ordem no banco: `make migrate-up`, depois `make seed`. A API não migra sozinha. Os comandos estão no [README](../README.md).
