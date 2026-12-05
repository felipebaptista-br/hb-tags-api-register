# Erros da API — códigos e textos em português

A API responde erros só com código curto:

```json
{"error":"codigo_curto"}
```

Não há campo `message` no wire. Textos de UI ficam no client (`hb-tags-client`), espelhando este catálogo.

**Regra de exibição no front:** sempre mostrar o texto detalhado **e** o código entre parênteses, para debug (fetch server-side):

```text
Esta pulseira não está disponível para ativação. (conflict)
```

Código novo na API → atualizar este arquivo, [`API.md`](API.md), [`AGENTS.md`](../AGENTS.md) e `types/api.ts` do client no mesmo esforço.

---

## 1. Códigos oficiais (API)

| Código | HTTP | Quando (resumo) | Mensagem padrão (PT) |
| --- | --- | --- | --- |
| `unauthorized` | 401 | JWT ausente/inválido/expirado; login inválido; senha atual errada; `x-api-key` inválida (admin) | Sua sessão é inválida ou expirou. Entre novamente. |
| `invalid_code` | 401 | Código de e-mail inexistente, errado ou expirado (verify / reset / change) | O código informado é inválido ou expirou. Solicite um código novo. |
| `invalid_body` | 400 | JSON inválido, campos fora da regra, corpo acima do limite (4 KB auth / 64 KB me) | Os dados enviados são inválidos. Confira o formulário e tente novamente. |
| `invalid_query` | 400 | Query de listagem admin inválida (`limit`, `offset`, `batch`, `format`) | Os parâmetros da consulta são inválidos. |
| `email_taken` | 409 | Cadastro com e-mail já verificado | Este e-mail já está cadastrado e verificado. Faça login ou recupere a senha. |
| `conflict` | 409 | Estado da tag não permite a operação; lote admin já existente | A operação não pode ser concluída no estado atual. |
| `not_found` | 404 | Rota desconhecida; id inválido; tag inexistente/outro dono; público sem `ACTIVATED` | Recurso não encontrado. |
| `method_not_allowed` | 405 | Método HTTP que a rota não aceita | Este método não é permitido nesta rota. |
| `rate_limited` | 429 | Mais de 5 rps / burst 20 por IP | Muitas tentativas em pouco tempo. Aguarde alguns segundos e tente novamente. |
| `timeout` | 503 | Request passou do prazo (~10s; QR admin ~3 min) | A operação demorou demais e foi interrompida. Tente novamente. |
| `internal` | 500 | Falha interna, panic, ou falha ao gravar/enviar e-mail | Erro interno no servidor. Tente novamente em instantes. Se persistir, contate o suporte. |
| `id_generation_failed` | 500 | Admin não conseguiu gerar ids únicos no lote | Não foi possível gerar identificadores únicos para as pulseiras. Tente novamente. |
| `unavailable` | 503 | `GET /healthz` e o banco não responde ao ping | Serviço temporariamente indisponível. Tente novamente em instantes. |

---

## 2. Pseudo-códigos só do client

Não vêm da API. Usar no `catch` / corpo ilegível:

| Chave | Quando | Mensagem (PT) |
| --- | --- | --- |
| `network` | `fetch` falhou (rede, DNS, CORS no browser, abort) | Falha de conexão com o servidor. Verifique a internet e tente novamente. |
| `unknown` | HTTP de erro sem `error` conhecido / JSON inesperado | Resposta inesperada do servidor. Tente novamente. |

Formato: `` `${texto} (${chave})` `` — ex. `… (network)`.

---

## 3. Overrides por operação (client)

Resolver assim: override do contexto → mensagem padrão do código → `unknown`.

Contextos alinhados aos services do client.

### `register` — `POST /api/auth/register`

| Código | Mensagem |
| --- | --- |
| `invalid_body` | Nome, e-mail, senha (8–72 caracteres) ou consentimento inválidos. Corpo máximo 4 KB. |
| `email_taken` | Este e-mail já está cadastrado e verificado. Faça login ou use “Esqueci a senha”. |
| `rate_limited` | Muitas tentativas de cadastro. Aguarde e tente de novo. |
| `internal` | Não foi possível concluir o cadastro ou enviar o e-mail de verificação. Tente novamente. Se o e-mail já foi criado, use “Reenviar código”. |
| `timeout` | O cadastro demorou demais. Confira se a conta foi criada antes de tentar de novo. |

### `verifyEmail` — `POST /api/auth/verify-email`

| Código | Mensagem |
| --- | --- |
| `invalid_body` | Informe um e-mail válido e o código de 6 dígitos. |
| `invalid_code` | Código inválido ou expirado (válido por 15 minutos, uso único). Solicite um novo código. |
| `internal` | Não foi possível confirmar o e-mail. Tente novamente. |
| `rate_limited` | Muitas tentativas de verificação. Aguarde e tente de novo. |

### `verifyEmailResend` — `POST /api/auth/verify-email/resend`

| Código | Mensagem |
| --- | --- |
| `invalid_body` | Informe um e-mail válido (até 254 caracteres). |
| `internal` | Não foi possível reenviar o código. Tente novamente em instantes. |
| `rate_limited` | Muitos reenvios. Aguarde alguns minutos antes de pedir outro código. |

Nota: sucesso e conta inexistente/já verificada respondem `204` opaco — **não** é erro.

### `login` — `POST /api/auth/login`

| Código | Mensagem |
| --- | --- |
| `invalid_body` | Informe e-mail e senha válidos. |
| `unauthorized` | E-mail ou senha incorretos, ou o e-mail ainda não foi verificado. Confirme o e-mail ou use “Esqueci a senha”. |
| `rate_limited` | Muitas tentativas de login. Aguarde e tente de novo. |
| `internal` | Não foi possível entrar. Tente novamente. |

### `passwordForgot` — `POST /api/auth/password/forgot`

| Código | Mensagem |
| --- | --- |
| `invalid_body` | Informe um e-mail válido. |
| `internal` | Não foi possível processar o pedido de redefinição. Tente novamente. |
| `rate_limited` | Muitos pedidos de redefinição. Aguarde e tente de novo. |

Nota: sucesso e conta inexistente/não verificada → `204` opaco.

### `passwordReset` — `POST /api/auth/password/reset`

| Código | Mensagem |
| --- | --- |
| `invalid_body` | E-mail, código (6 dígitos) ou nova senha (8–72 caracteres) inválidos. |
| `invalid_code` | Código inválido ou expirado, ou a conta não está apta a redefinir. Solicite um código novo. |
| `internal` | Não foi possível redefinir a senha. Tente novamente. |
| `rate_limited` | Muitas tentativas de redefinição. Aguarde e tente de novo. |

### `passwordChangeRequest` — `POST /api/auth/password/change-request`

| Código | Mensagem |
| --- | --- |
| `unauthorized` | Sua sessão é inválida ou expirou. Entre novamente para trocar a senha. |
| `internal` | Não foi possível enviar o código de troca de senha. Tente novamente. |
| `rate_limited` | Muitos pedidos de troca. Aguarde e tente de novo. |

### `passwordChange` — `POST /api/auth/password/change`

| Código | Mensagem |
| --- | --- |
| `invalid_body` | Senha atual, código (6 dígitos) ou nova senha (8–72) inválidos. |
| `unauthorized` | Senha atual incorreta ou sessão inválida. O código de e-mail **não** é consumido se a senha atual estiver errada. |
| `invalid_code` | Código de troca inválido ou expirado. Solicite um código novo. |
| `internal` | Não foi possível alterar a senha. Tente novamente. |
| `rate_limited` | Muitas tentativas de troca de senha. Aguarde e tente de novo. |

### `meTagsList` — `GET /api/me/tags`

| Código | Mensagem |
| --- | --- |
| `unauthorized` | Sua sessão é inválida ou expirou. Entre novamente para ver suas pulseiras. |
| `internal` | Não foi possível carregar suas pulseiras. Tente novamente. |
| `timeout` | A listagem demorou demais. Atualize a página. |

### `meTagGet` — `GET /api/me/tags/{id}`

| Código | Mensagem |
| --- | --- |
| `unauthorized` | Sua sessão é inválida ou expirou. Entre novamente. |
| `not_found` | Pulseira não encontrada nesta conta (id inválido, inexistente ou de outro dono). |
| `internal` | Não foi possível carregar a pulseira. Tente novamente. |

### `meTagPatch` — `PATCH /api/me/tags/{id}`

| Código | Mensagem |
| --- | --- |
| `unauthorized` | Sua sessão é inválida ou expirou. Entre novamente. |
| `not_found` | Id de pulseira fora do formato esperado. |
| `invalid_body` | Informe ao menos categoria ou perfil. Slug deve ser categoria ativa; `profile_data` deve ser objeto JSON (máx. 64 KB). |
| `conflict` | Pulseira inexistente, de outro dono ou não está `ACTIVATED` (não dá para editar). |
| `internal` | Não foi possível salvar as alterações. Tente novamente. |
| `rate_limited` | Muitas alterações em pouco tempo. Aguarde e tente de novo. |

### `meTagActivate` — `POST /api/me/tags/{id}/activate`

| Código | Mensagem |
| --- | --- |
| `unauthorized` | Sua sessão é inválida ou expirou. Entre novamente para ativar. |
| `not_found` | Id de pulseira fora do formato esperado. |
| `invalid_body` | Categoria obrigatória e ativa; `profile_data` deve ser objeto JSON. Corpo máximo 64 KB (fotos embutidas em base64 estouram fácil). |
| `conflict` | Pulseira inexistente ou não está mais `GENERATED` (já ativada, suspensa, perdida ou com dono). |
| `internal` | Não foi possível ativar a pulseira. Tente novamente. |
| `rate_limited` | Muitas tentativas de ativação. Aguarde e tente de novo. |
| `timeout` | A ativação demorou demais. Verifique se a pulseira foi ativada antes de tentar de novo. |

### `meTagSuspend` — `POST /api/me/tags/{id}/suspend`

| Código | Mensagem |
| --- | --- |
| `unauthorized` | Sua sessão é inválida ou expirou. Entre novamente. |
| `not_found` | Id de pulseira fora do formato esperado. |
| `conflict` | Não foi possível suspender: pulseira inexistente, de outro dono ou não está `ACTIVATED`. A suspensão é irreversível para o dono. |
| `internal` | Não foi possível suspender a pulseira. Tente novamente. |

### `tagResolve` — `GET /api/tags/{id}/resolve`

Em geral devolve `200` com `action` (`activate` \| `informations` \| `lost` \| `suspended` \| `not_found`). Erros de transporte:

| Código | Mensagem |
| --- | --- |
| `internal` | Não foi possível consultar o estado da pulseira. Tente novamente. |
| `timeout` | A consulta demorou demais. Atualize a página. |
| `rate_limited` | Muitas consultas. Aguarde e tente de novo. |

Tratar `action: "not_found"` / `lost` / `suspended` na UI de fluxo, não como `ApiFailure`.

### `publicTag` — `GET /api/public/tags/{id}`

| Código | Mensagem |
| --- | --- |
| `not_found` | Perfil público indisponível: id inválido, pulseira inexistente ou não está ativada. |
| `internal` | Não foi possível carregar o perfil público. Tente novamente. |
| `timeout` | O carregamento demorou demais. Atualize a página. |

### `categories` — `GET /api/categories`

| Código | Mensagem |
| --- | --- |
| `internal` | Não foi possível carregar as categorias. Tente novamente. |
| `timeout` | O carregamento das categorias demorou demais. Atualize a página. |
| `unavailable` | Serviço indisponível no momento. Tente novamente em instantes. |

### `healthz` — `GET /healthz`

| Código | Mensagem |
| --- | --- |
| `unavailable` | A API ou o banco não estão respondendo. |

### Operações admin (opcional no client)

| Contexto | Código | Mensagem |
| --- | --- | --- |
| `adminTagsCreate` | `unauthorized` | Chave de API admin inválida ou ausente. |
| `adminTagsCreate` | `invalid_body` | `quantity` (1–1000) ou `batch` (1–50) inválidos. |
| `adminTagsCreate` | `conflict` | Já existe um lote com este nome. Escolha outro `batch`. |
| `adminTagsCreate` | `id_generation_failed` | Falha ao gerar ids únicos. Tente novamente. |
| `adminTagReset` | `unauthorized` | Chave de API admin inválida ou ausente. |
| `adminTagReset` | `not_found` | Pulseira inexistente ou id fora do alfabeto. |
| `adminTagReset` | `conflict` | A pulseira já está `GENERATED` (nada a resetar). |
| `adminTagReset` | `internal` | Não foi possível resetar a pulseira. |

---

## 4. Implementação sugerida no client

```ts
messageForApiError(code, context) // override → default → unknown
// retorno: `${texto} (${code})`
```

Ver prompt operacional em [`FRONT_ERRORS_PROMPT.md`](FRONT_ERRORS_PROMPT.md).
