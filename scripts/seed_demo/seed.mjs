/**
 * Local-only demo kit for client presentation.
 * Run from repo root: node scripts/seed_demo/seed.mjs
 */
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import bcrypt from "bcryptjs";
import pg from "pg";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(__dirname, "../..");
const apiBase = "http://localhost:8080";
const appBase = "http://localhost:3000";
const batchName = "demo-cliente";

const verified = {
  email: "cliente.demo@hbtags.demo",
  password: "DemoCliente@2026",
  name: "Maria Demo",
  phone: "+5511999990001",
};
const pending = {
  email: "pendente.demo@hbtags.demo",
  password: "Pendente@2026",
  passwordRetry: "Pendente@2026b",
  name: "Joao Pendente",
  phone: "+5511999990002",
};

function loadDotEnv(filePath) {
  const raw = fs.readFileSync(filePath, "utf8");
  for (const line of raw.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith("#")) continue;
    const i = trimmed.indexOf("=");
    if (i < 0) continue;
    const key = trimmed.slice(0, i).trim();
    let val = trimmed.slice(i + 1).trim();
    if (
      (val.startsWith('"') && val.endsWith('"')) ||
      (val.startsWith("'") && val.endsWith("'"))
    ) {
      val = val.slice(1, -1);
    }
    if (!process.env[key]) process.env[key] = val;
  }
}

async function api(method, urlPath, { body, headers } = {}) {
  const res = await fetch(`${apiBase}${urlPath}`, {
    method,
    headers: {
      Accept: "application/json",
      ...(body ? { "Content-Type": "application/json" } : {}),
      ...headers,
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  let data = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = text;
  }
  if (!res.ok) {
    throw new Error(`${method} ${urlPath} -> ${res.status} ${text}`);
  }
  return data;
}

function buildFicha({ tags, verifiedId, pendingId }) {
  const [gen1, activated, suspended, lost, gen2] = tags;
  return `# Ficha demo cliente — HB Tags (local)

Gerado automaticamente por \`node scripts/seed_demo/seed.mjs\`. Só para localhost.

## Contas

| Papel | Nome | E-mail | Senha | Notas |
| --- | --- | --- | --- | --- |
| Verificada (pronta) | ${verified.name} | \`${verified.email}\` | \`${verified.password}\` | id \`${verifiedId}\` — login direto |
| Pendente (re-cadastro) | ${pending.name} | \`${pending.email}\` | \`${pending.password}\` → re-cadastro \`${pending.passwordRetry}\` | id \`${pendingId}\` — sem e-mail verificado |

## Pulseiras (batch \`${batchName}\`)

| Cenário | Tag ID | Access code | URL |
| --- | --- | --- | --- |
| GENERATED (ativar) | \`${gen1.id}\` | \`${gen1.access_code}\` | ${appBase}/${gen1.id} |
| ACTIVATED (perfil) | \`${activated.id}\` | (já usada) | ${appBase}/${activated.id} → informations |
| SUSPENDED | \`${suspended.id}\` | (já usada) | ${appBase}/${suspended.id} → suspended |
| LOST | \`${lost.id}\` | (já usada) | ${appBase}/${lost.id} → lost |
| GENERATED (reserva) | \`${gen2.id}\` | \`${gen2.access_code}\` | ${appBase}/${gen2.id} |
| not_found | \`23456789ZZ\` | — | ${appBase}/23456789ZZ |

## Links rápidos

- Front: ${appBase}
- Entrar: ${appBase}/entrar
- Cadastrar: ${appBase}/cadastrar
- Conta: ${appBase}/conta/pulseiras
- Perfil público: ${appBase}/${activated.id}/informations
- Suspendida: ${appBase}/${suspended.id}/suspended
- Perdida: ${appBase}/${lost.id}/lost
- Ativar: ${appBase}/${gen1.id}/activate (código \`${gen1.access_code}\`)

## Roteiro sugerido

1. Abrir landing \`/\`.
2. \`/cadastrar\` com \`${pending.email}\` / \`${pending.password}\` → OTP.
3. Voltar e **cadastrar de novo** o mesmo e-mail com senha \`${pending.passwordRetry}\` (reenvio / update).
4. Login com \`${verified.email}\` / \`${verified.password}\` → lista de pulseiras.
5. Abrir URLs GENERATED / ACTIVATED / SUSPENDED / LOST / not_found.
6. Ativar a GENERATED com o access code; editar contato; opcional suspender a reserva.
`;
}

async function main() {
  loadDotEnv(path.join(root, ".env"));
  const adminKey = process.env.ADMIN_API_KEY;
  const databaseURL = process.env.DATABASE_URL;
  if (!adminKey || !databaseURL) {
    throw new Error("ADMIN_API_KEY and DATABASE_URL required in .env");
  }

  const health = await api("GET", "/healthz");
  if (health?.status !== "ok") {
    throw new Error(`API unhealthy: ${JSON.stringify(health)}`);
  }

  const client = new pg.Client({ connectionString: databaseURL });
  await client.connect();

  try {
    const { rows: cats } = await client.query(
      `SELECT COUNT(*)::int AS n FROM category WHERE active`,
    );
    if (cats[0].n === 0) {
      throw new Error("no active categories; run make seed first");
    }

    await client.query(`DELETE FROM tag WHERE batch = $1`, [batchName]);
    await client.query(`DELETE FROM "user" WHERE email = ANY($1::text[])`, [
      [verified.email, pending.email],
    ]);

    const created = await api("POST", "/api/admin/tags", {
      headers: { "x-api-key": adminKey },
      body: { quantity: 5, batch: batchName },
    });
    const tags = created.tags;
    if (!tags || tags.length !== 5) {
      throw new Error(`expected 5 tags, got ${tags?.length}`);
    }

    const verifiedHash = await bcrypt.hash(verified.password, 10);
    const pendingHash = await bcrypt.hash(pending.password, 10);
    const now = new Date().toISOString();

    const v = await client.query(
      `INSERT INTO "user" (name, email, phone, consent_at, password_hash, email_verified_at)
       VALUES ($1, $2, $3, $4, $5, $4)
       RETURNING id::text`,
      [verified.name, verified.email, verified.phone, now, verifiedHash],
    );
    const verifiedId = v.rows[0].id;

    const p = await client.query(
      `INSERT INTO "user" (name, email, phone, consent_at, password_hash, email_verified_at)
       VALUES ($1, $2, $3, $4, $5, NULL)
       RETURNING id::text`,
      [pending.name, pending.email, pending.phone, now, pendingHash],
    );
    const pendingId = p.rows[0].id;

    const login = await api("POST", "/api/auth/login", {
      body: { email: verified.email, password: verified.password },
    });
    const token = login.token;
    if (!token) throw new Error("empty login token");

    const authHeaders = { Authorization: `Bearer ${token}` };

    await api("POST", `/api/me/tags/${tags[1].id}/activate`, {
      headers: authHeaders,
      body: {
        access_code: tags[1].access_code,
        category_slug: "elderly",
        profile_data: {
          identity: { display_name: "Dona Ana", age_range: "70-79" },
          health: { allergies: ["Dipirona"] },
          contacts: [{ name: "Maria Demo", phone: verified.phone }],
        },
      },
    });

    await api("POST", `/api/me/tags/${tags[2].id}/activate`, {
      headers: authHeaders,
      body: {
        access_code: tags[2].access_code,
        category_slug: "pet",
        profile_data: {
          identity: { display_name: "Rex" },
          contacts: [{ name: "Maria Demo", phone: verified.phone }],
          extra: { notes: "Demo suspensa" },
        },
      },
    });
    await api("POST", `/api/me/tags/${tags[2].id}/suspend`, {
      headers: authHeaders,
    });

    await api("POST", `/api/me/tags/${tags[3].id}/activate`, {
      headers: authHeaders,
      body: {
        access_code: tags[3].access_code,
        category_slug: "neurodivergent",
        profile_data: {
          identity: { display_name: "Pedro" },
          contacts: [{ name: "Maria Demo", phone: verified.phone }],
          instructions: { how_to_help: "Falar com calma" },
        },
      },
    });
    await client.query(`UPDATE tag SET status = 'LOST' WHERE id = $1`, [
      tags[3].id,
    ]);

    const ficha = buildFicha({ tags, verifiedId, pendingId });
    const outPath = path.join(root, "scripts", "demo_cliente.md");
    fs.writeFileSync(outPath, ficha, "utf8");
    process.stdout.write(ficha);
    process.stderr.write(`\nWrote ${outPath}\n`);
  } finally {
    await client.end();
  }
}

main().catch((err) => {
  console.error("seed_demo:", err.message || err);
  process.exit(1);
});
