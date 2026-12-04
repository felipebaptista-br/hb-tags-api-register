# Volumetria e custo de armazenamento (Postgres / Neon)

Estimativa de quanto espaço as pulseiras (QR / tags) ocupam no banco, para decidir se o plano **Free** do Neon basta ou se vale pagar storage. Foco em **dados no Postgres**, não no ZIP de imagens QR nem em hosting de foto.

Preços abaixo são públicos, em USD, e mudam. Confira [Neon Pricing](https://neon.com/pricing) antes de fechar contrato. Valores de tamanho são **ordens de grandeza** para planejamento (não medição `pg_total_relation_size` ao vivo).

## O que entra no banco

| Tabela | Papel no volume |
| --- | --- |
| `tag` | Dominante. Uma linha por QR. `profile_data` (jsonb) só depois da ativação |
| `"user"` | Conta do responsável (~0,5–1 KB). MVP típico: **1–3 tags por usuário** |
| `category` | Fixo (~3 slugs no seed). `fields_schema` é grande uma vez, não cresce com QR |
| `email_challenge` | Efêmero (códigos 15 min). Irrelevante no longo prazo |

Fotos de perfil, se existirem em `profile_data` antigo, são **URL** (não blob). O schema ativo de categorias não expõe mais campo de imagem.

Teto de escrita de perfil na API: body de activate / PATCH `/api/me/tags/{id}` com no máximo **64 KB** (`maxMeBody`).

Overhead de linha + índices: fator ~**1,5–2×** sobre o payload lógico, já embutido nas faixas abaixo.

## Tamanho por tag

| Cenário | Conteúdo | Ordem de grandeza (com overhead) |
| --- | --- | --- |
| `GENERATED` (estoque) | `id`, `status`, `batch`, `pin_hash`, timestamps; sem dono/perfil | **~0,5–1 KB** |
| Ativada **média** | Perfil preenchido de forma realista (textos, contatos, medicações, `visibility`) | `profile_data` ~2–5 KB → tag **~4–8 KB** |
| Ativada **teto** | `profile_data` no limite do body (~64 KB) | tag **~70–80 KB** |

Para as tabelas de escala usamos âncoras conservadoras: **1 KB** (`GENERATED`), **6 KB** (ativada média), **75 KB** (ativada teto).

### Exemplo de perfil médio (pet, compacto)

Ancora da média (~2–3 KB de JSON; com overhead da linha cai na faixa 4–8 KB):

```json
{
  "identity": {
    "display_name": "Thor"
  },
  "extra": {
    "species": "dog",
    "breed": "SRD",
    "sex": "male",
    "neutered": true,
    "coat_color": "caramelo",
    "birth_date": "2020-05-12",
    "size": "medium",
    "weight_kg": "14",
    "microchip": "985112004567890",
    "vaccinated_rabies": true,
    "temperament": "friendly",
    "tutor_city": "São Paulo",
    "tutor_address": "Rua Exemplo, 100",
    "lost_message": "Se encontrado, ligue. Recompensa."
  },
  "health": {
    "allergies": ["frango"],
    "critical_alerts": ["epilepsy"],
    "medications": [{"name": "Fenobarbital", "dose": "1/2 cp 12/12h"}],
    "vet": "Clínica Vet Centro"
  },
  "contacts": [
    {"name": "Ana", "phone": "+5511999990000", "relation": "tutor"},
    {"name": "Bruno", "phone": "+5511888880000", "relation": "familiar"}
  ],
  "visibility": {
    "identity.display_name": "public",
    "extra.tutor_address": "private",
    "contacts": "restricted"
  }
}
```

## Neon (referência de storage)

| Plano | Storage (Postgres) | Preço storage (aprox.) |
| --- | --- | --- |
| Free | **1 GB** por projeto (teto de conta ~20 GB entre projetos) | US$ 0 |
| Launch / Scale (pago) | cresce com o uso | **~US$ 0,35 / GB-mês** |

O Free também limita **compute (CU-hours)** e **transferência de rede**. Este documento foca em **disco**: estourar 1 GB no Free bloqueia escritas que aumentem storage até liberar espaço ou migrar de plano. Compute/transfer são outro eixo (tráfego de QR + API).

## Quantas tags cabem em 1 GB (Free)

| Mix | Tamanho médio usado | Tags ≈ em 1 GB |
| --- | --- | --- |
| 100% `GENERATED` @ 0,5 KB | 0,5 KB | ~**2.000.000** |
| 100% `GENERATED` @ 1 KB | 1 KB | ~**1.000.000** |
| 80% GENERATED + 20% ativadas médias | 0,8×1 + 0,2×6 = **2 KB** | ~**500.000** |
| 50% GENERATED + 50% ativadas médias | 0,5×1 + 0,5×6 = **3,5 KB** | ~**300.000** |
| 100% ativadas médias @ 6 KB | 6 KB | ~**170.000** |
| 100% ativadas no teto @ 75 KB | 75 KB | ~**14.000** |

Usuários e categorias somam pouco frente a dezenas de milhares de tags; ignore-os no MVP ou reserve ~1–5% de folga.

## Storage por volume de QRCodes

### Mix 80% estoque + 20% ativadas (média)

| Tags | Storage ≈ |
| --- | --- |
| 1.000 | ~2 MB |
| 10.000 | ~20 MB |
| 50.000 | ~100 MB |
| 100.000 | ~200 MB |
| 500.000 | ~1,0 GB (limite Free) |

### Mix 50% / 50% (ativação mais forte)

| Tags | Storage ≈ |
| --- | --- |
| 1.000 | ~3,5 MB |
| 10.000 | ~35 MB |
| 50.000 | ~175 MB |
| 100.000 | ~350 MB |
| 500.000 | ~1,75 GB (já exige plano pago ou mais de um projeto Free) |

### Pior caso (todas ativadas no teto 64 KB)

| Tags | Storage ≈ |
| --- | --- |
| ~14.000 | ~1 GB (teto Free) |
| 50.000 | ~3,7 GB |
| 100.000 | ~7,3 GB |

Na prática o teto de 64 KB por request é raro (perfil “médio” fica bem abaixo). Use a coluna média para decisão de negócio; use o teto só como stress test.

## Custo / item (storage no plano pago)

Fórmula: `(GB × US$ 0,35) / N tags` por mês. No Free, storage = **US$ 0** até estourar 1 GB.

| Cenário | Tags | Storage ≈ | US$/mês (storage) | US$/tag-mês | US$/1.000 tags-mês |
| --- | --- | --- | --- | --- | --- |
| Mix 80/20 | 100.000 | 0,20 GB | ~0,07 | ~0,0000007 | ~0,0007 |
| Mix 50/50 | 100.000 | 0,35 GB | ~0,12 | ~0,0000012 | ~0,0012 |
| Mix 80/20 | 500.000 | 1,0 GB | ~0,35 | ~0,0000007 | ~0,0007 |
| Mix 50/50 | 500.000 | 1,75 GB | ~0,61 | ~0,0000012 | ~0,0012 |
| Teto 64 KB | 100.000 | 7,3 GB | ~2,56 | ~0,000026 | ~0,026 |

Conclusão de preço: **storage por tag é centavos de milésimo de dólar** nas faixas realistas. O gatilho para “pagar o banco” no Neon costuma ser antes o **limite Free de 1 GB / CU-hours / transfer**, não o US$/GB em si.

## Quando o Free deixa de bastar (storage)

- **MVP / primeiras dezenas de milhares** de QRs com ativação parcial e perfil médio: cabe folgado em **1 GB**.
- **~500k tags** no mix 80/20 ou **~300k** no 50/50: encosta no teto Free de storage.
- **Ativação quase total + perfis inchados** (perto do teto 64 KB): o Free pode falhar já na casa de **~10–15k** tags.
- Pagamento Launch: storage barato; avalie também compute sempre ligado e tráfego público dos QR.

## Como validar com o banco real

No Postgres (Neon SQL Editor ou `psql`):

```sql
SELECT pg_size_pretty(pg_database_size(current_database())) AS db;
SELECT pg_size_pretty(pg_total_relation_size('tag')) AS tag_total;
SELECT status, count(*), pg_size_pretty(sum(pg_column_size(t.*))::bigint) AS approx_rows
FROM tag t
GROUP BY status;
```

Compare com as faixas deste doc e ajuste a âncora (1 / 6 / 75 KB) se a média real divergir.

## Relacionado

- Contrato HTTP e limite 64 KB: [API.md](API.md)
- Custos de e-mail: [EMAIL_COSTS.md](EMAIL_COSTS.md)
