# Ficha demo cliente — HB Tags (local)

Gerado automaticamente por `node scripts/seed_demo/seed.mjs`. Só para localhost.

## Contas

| Papel | Nome | E-mail | Senha | Notas |
| --- | --- | --- | --- | --- |
| Verificada (pronta) | Maria Demo | `cliente.demo@hbtags.demo` | `DemoCliente@2026` | id `d8ba5231-2155-445e-887f-db7864da1681` — login direto |
| Pendente (re-cadastro) | Joao Pendente | `pendente.demo@hbtags.demo` | `Pendente@2026` → re-cadastro `Pendente@2026b` | id `84f72a33-cac4-46b1-9c34-21ba301a6005` — sem e-mail verificado |

## Pulseiras (batch `demo-cliente`)

| Cenário | Tag ID | Access code | URL |
| --- | --- | --- | --- |
| GENERATED (ativar) | `SWTW9M6ZFZ` | `DXK6RCFD` | http://localhost:3000/SWTW9M6ZFZ |
| ACTIVATED (perfil) | `6RAKWWQCP9` | (já usada) | http://localhost:3000/6RAKWWQCP9 → informations |
| SUSPENDED | `99E7JVPY2G` | (já usada) | http://localhost:3000/99E7JVPY2G → suspended |
| LOST | `2SNN9A969A` | (já usada) | http://localhost:3000/2SNN9A969A → lost |
| GENERATED (reserva) | `KUWC3CJHP8` | `JYZGBQVP` | http://localhost:3000/KUWC3CJHP8 |
| not_found | `23456789ZZ` | — | http://localhost:3000/23456789ZZ |

## Links rápidos

- Front: http://localhost:3000
- Entrar: http://localhost:3000/entrar
- Cadastrar: http://localhost:3000/cadastrar
- Conta: http://localhost:3000/conta/pulseiras
- Perfil público: http://localhost:3000/6RAKWWQCP9/informations
- Suspendida: http://localhost:3000/99E7JVPY2G/suspended
- Perdida: http://localhost:3000/2SNN9A969A/lost
- Ativar: http://localhost:3000/SWTW9M6ZFZ/activate (código `DXK6RCFD`)

## Roteiro sugerido

1. Abrir landing `/`.
2. `/cadastrar` com `pendente.demo@hbtags.demo` / `Pendente@2026` → OTP.
3. Voltar e **cadastrar de novo** o mesmo e-mail com senha `Pendente@2026b` (reenvio / update).
4. Login com `cliente.demo@hbtags.demo` / `DemoCliente@2026` → lista de pulseiras.
5. Abrir URLs GENERATED / ACTIVATED / SUSPENDED / LOST / not_found.
6. Ativar a GENERATED com o access code; editar contato; opcional suspender a reserva.
