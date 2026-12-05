# Prompt — mensagens de erro da API no `hb-tags-client`

Copie o bloco abaixo para um agente no repositório **hb-tags-client**. Fonte da verdade dos textos: [`ERRORS.md`](ERRORS.md) no repo da API (`hb-tags-api-register`).

---

## Prompt (colar no client)

```text
Contexto: hb-tags-client (Next.js). A API hb-tags-api-register responde erros só com:
{"error":"codigo_curto"}
Não há campo message. O debug no front é difícil porque vários fetches são server-side.

Objetivo: centralizar chave → texto em português detalhado, com override por operação, e SEMPRE exibir o código no UI.

Fonte obrigatória dos textos: docs/ERRORS.md do repo da API (defaults + overrides por contexto). Espelhe os textos; não invente códigos novos na API.

### Padrão

1. Criar `lib/api-error-messages.ts` (ou equivalente perto de `types/api.ts`) com:
   - `ApiErrorContext` union alinhada às operações dos services, no mínimo:
     register | verifyEmail | verifyEmailResend | login | passwordForgot | passwordReset |
     passwordChangeRequest | passwordChange | meTagsList | meTagGet | meTagPatch |
     meTagActivate | meTagSuspend | tagResolve | publicTag | categories | healthz |
     adminTagsCreate | adminTagReset
   - Mapas: `defaultMessages: Record<ApiErrorCode, string>` e `contextMessages: Partial<Record<ApiErrorContext, Partial<Record<ApiErrorCode, string>>>>`
   - Pseudo: `network` e `unknown` (só client)
   - `messageForApiError(code: ApiErrorCode | "network" | "unknown", context?: ApiErrorContext): string`
     Resolução: override do contexto → default do código → unknown
     Formato FIXO do retorno: `${texto} (${code})`
     Ex.: "Esta pulseira não está disponível para ativação. (conflict)"
   - Helper opcional: `messageFromApiResult(result, context)` quando `!result.ok`

2. Garantir que `types/api.ts` → `apiErrorCodes` inclui todos os códigos oficiais:
   unauthorized, invalid_code, invalid_body, invalid_query, email_taken, conflict, not_found,
   method_not_allowed, rate_limited, timeout, internal, id_generation_failed, unavailable

3. Substituir strings genéricas "Não foi possível …" nos forms/pages por `messageForApiError`:
   - components/auth/* (create-account, verify-email, login, forgot, reset, …)
   - components/tags/activate-form.tsx — REMOVER `activateErrorMessage` local
   - pages que falham no fetch SSR (home, activate page, informations/public, etc.)
   - Em `catch` de rede: `messageForApiError("network", context)`
   - Corpo sem código conhecido: `messageForApiError("unknown", context)`

4. `tagResolve` com `action: not_found | lost | suspended` NÃO é ApiFailure — tratar no fluxo de UI; só usar o catálogo para HTTP de erro / network.

5. Diff mínimo. Não mudar contrato da API. Não adicionar toasts obrigatórios se o padrão atual é `formError` / texto na página — só unificar a mensagem.
6. Manter textos em português. Não commitar segredos.

Critério de pronto:
- Nenhum form de auth/activate com fallback genérico sem código.
- Uma função central usada por client e server components.
- Código da API sempre visível entre parênteses na mensagem ao usuário.
```

---

## Checklist rápido (após aplicar no client)

- [ ] `lib/api-error-messages.ts` (ou path equivalente) existe
- [ ] Forms de auth + activate usam `messageForApiError`
- [ ] Pages SSR com falha de fetch usam a mesma função
- [ ] `apiErrorCodes` completo
- [ ] Formato `texto (codigo)` em todos os erros de API/rede
