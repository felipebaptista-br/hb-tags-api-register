// One-shot local demo kit for client presentation.
// Usage (from repo root, with API up): go run ./scripts/seed_demo
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/felipebaptista-br/hb-tags-api-register/internal/auth"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	batchName     = "demo-cliente"
	appBase       = "http://localhost:3000"
	apiBase       = "http://localhost:8080"
	verifiedEmail = "cliente.demo@hbtags.demo"
	verifiedPass  = "DemoCliente@2026"
	verifiedName  = "Maria Demo"
	pendingEmail  = "pendente.demo@hbtags.demo"
	pendingPass   = "Pendente@2026"
	pendingName   = "Joao Pendente"
	pendingPass2  = "Pendente@2026b"
)

type createdTag struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	URL        string `json:"url"`
	AccessCode string `json:"access_code"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "seed_demo: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	root, err := findRepoRoot()
	if err != nil {
		return err
	}
	if err := loadDotEnv(filepath.Join(root, ".env")); err != nil {
		return err
	}
	adminKey := os.Getenv("ADMIN_API_KEY")
	databaseURL := os.Getenv("DATABASE_URL")
	if adminKey == "" || databaseURL == "" {
		return fmt.Errorf("ADMIN_API_KEY and DATABASE_URL required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping db: %w", err)
	}

	var catCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM category WHERE active`).Scan(&catCount); err != nil {
		return err
	}
	if catCount == 0 {
		return fmt.Errorf("no active categories; run make seed first")
	}

	// Clean previous demo tags/users (best-effort).
	if _, err := pool.Exec(ctx, `DELETE FROM tag WHERE batch = $1`, batchName); err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `DELETE FROM "user" WHERE email = ANY($1::text[])`, []string{verifiedEmail, pendingEmail}); err != nil {
		return err
	}

	tags, err := createAdminTags(adminKey, 5)
	if err != nil {
		return err
	}
	if len(tags) != 5 {
		return fmt.Errorf("expected 5 tags, got %d", len(tags))
	}

	verifiedHash, err := auth.HashPassword(verifiedPass)
	if err != nil {
		return err
	}
	pendingHash, err := auth.HashPassword(pendingPass)
	if err != nil {
		return err
	}
	now := time.Now().UTC()

	var verifiedID string
	err = pool.QueryRow(ctx, `
		INSERT INTO "user" (name, email, phone, consent_at, password_hash, email_verified_at)
		VALUES ($1, $2, $3, $4, $5, $4)
		RETURNING id::text
	`, verifiedName, verifiedEmail, "+5511999990001", now, verifiedHash).Scan(&verifiedID)
	if err != nil {
		return fmt.Errorf("insert verified user: %w", err)
	}

	var pendingID string
	err = pool.QueryRow(ctx, `
		INSERT INTO "user" (name, email, phone, consent_at, password_hash, email_verified_at)
		VALUES ($1, $2, $3, $4, $5, NULL)
		RETURNING id::text
	`, pendingName, pendingEmail, "+5511999990002", now, pendingHash).Scan(&pendingID)
	if err != nil {
		return fmt.Errorf("insert pending user: %w", err)
	}

	token, err := login(verifiedEmail, verifiedPass)
	if err != nil {
		return fmt.Errorf("login verified: %w", err)
	}

	// tags[0] stays GENERATED (scan → activate)
	// tags[1] ACTIVATED elderly public profile
	if err := activateTag(token, tags[1].ID, "elderly", map[string]any{
		"identity": map[string]any{
			"full_name":    "Ana Souza",
			"display_name": "Dona Ana",
			"birth_date":   "1952-03-15",
		},
		"health":   map[string]any{"allergies": []string{"Dipirona"}},
		"contacts": []map[string]any{{"name": "Maria Demo", "phone": "+5511999990001"}},
	}); err != nil {
		return fmt.Errorf("activate public: %w", err)
	}

	// tags[2] ACTIVATED then SUSPENDED
	if err := activateTag(token, tags[2].ID, "pet", map[string]any{
		"identity": map[string]any{"display_name": "Rex"},
		"extra": map[string]any{
			"tutor_name":  "Maria Demo",
			"tutor_phone": "+5511999990001",
			"species":     "dog",
			"breed":       "SRD",
			"sex":         "male",
			"neutered":    true,
			"temperament": "docile",
		},
	}); err != nil {
		return fmt.Errorf("activate for suspend: %w", err)
	}
	if err := suspendTag(token, tags[2].ID); err != nil {
		return fmt.Errorf("suspend: %w", err)
	}

	// tags[3] ACTIVATED then LOST via SQL
	if err := activateTag(token, tags[3].ID, "neurodivergent", map[string]any{
		"identity": map[string]any{"full_name": "Pedro Silva"},
		"extra": map[string]any{
			"guardians":          []string{"Maria Demo"},
			"communication_mode": "verbal",
		},
		"contacts":     []map[string]any{{"name": "Maria Demo", "phone": "+5511999990001"}},
		"instructions": map[string]any{"what_helps": "Falar com calma"},
	}); err != nil {
		return fmt.Errorf("activate for lost: %w", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE tag SET status = 'LOST' WHERE id = $1`, tags[3].ID); err != nil {
		return fmt.Errorf("mark lost: %w", err)
	}

	// tags[4] stays GENERATED (second live activate)

	ficha := buildFicha(tags, verifiedID, pendingID)
	outPath := filepath.Join(root, "scripts", "demo_cliente.md")
	if err := os.WriteFile(outPath, []byte(ficha), 0o644); err != nil {
		return err
	}
	fmt.Print(ficha)
	fmt.Fprintf(os.Stderr, "\nWrote %s\n", outPath)
	return nil
}

func createAdminTags(adminKey string, quantity int) ([]createdTag, error) {
	body, _ := json.Marshal(map[string]any{"quantity": quantity, "batch": batchName})
	req, err := http.NewRequest(http.MethodPost, apiBase+"/api/admin/tags", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", adminKey)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("admin create tags %d: %s", res.StatusCode, raw)
	}
	var payload struct {
		Tags []createdTag `json:"tags"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	return payload.Tags, nil
}

func login(email, password string) (string, error) {
	body, _ := json.Marshal(map[string]any{"email": email, "password": password})
	res, err := http.Post(apiBase+"/api/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("login %d: %s", res.StatusCode, raw)
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", err
	}
	if payload.Token == "" {
		return "", fmt.Errorf("empty token")
	}
	return payload.Token, nil
}

func activateTag(token, id, category string, profile map[string]any) error {
	body, _ := json.Marshal(map[string]any{
		"category_slug": category,
		"profile_data":  profile,
	})
	req, err := http.NewRequest(http.MethodPost, apiBase+"/api/me/tags/"+id+"/activate", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s activate %d: %s", id, res.StatusCode, raw)
	}
	return nil
}

func suspendTag(token, id string) error {
	req, err := http.NewRequest(http.MethodPost, apiBase+"/api/me/tags/"+id+"/suspend", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s suspend %d: %s", id, res.StatusCode, raw)
	}
	return nil
}

func buildFicha(tags []createdTag, verifiedID, pendingID string) string {
	gen1, gen2 := tags[0], tags[4]
	activated, suspended, lost := tags[1], tags[2], tags[3]
	var b strings.Builder
	b.WriteString("# Ficha demo cliente — HB Tags (local)\n\n")
	b.WriteString("Gerado automaticamente por `go run ./scripts/seed_demo`. Só para localhost.\n\n")
	b.WriteString("## Contas\n\n")
	b.WriteString("| Papel | Nome | E-mail | Senha | Notas |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	fmt.Fprintf(&b, "| Verificada (pronta) | %s | `%s` | `%s` | id `%s` — login direto |\n", verifiedName, verifiedEmail, verifiedPass, verifiedID)
	fmt.Fprintf(&b, "| Pendente (re-cadastro) | %s | `%s` | `%s` → re-cadastro `%s` | id `%s` — sem e-mail verificado |\n\n", pendingName, pendingEmail, pendingPass, pendingPass2, pendingID)

	b.WriteString("## Pulseiras (batch `demo-cliente`)\n\n")
	b.WriteString("| Cenário | Tag ID | Access code | URL |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	fmt.Fprintf(&b, "| GENERATED (ativar) | `%s` | `%s` | %s/%s |\n", gen1.ID, gen1.AccessCode, appBase, gen1.ID)
	fmt.Fprintf(&b, "| ACTIVATED (perfil) | `%s` | (já usada) | %s/%s → informations |\n", activated.ID, appBase, activated.ID)
	fmt.Fprintf(&b, "| SUSPENDED | `%s` | (já usada) | %s/%s → suspended |\n", suspended.ID, appBase, suspended.ID)
	fmt.Fprintf(&b, "| LOST | `%s` | (já usada) | %s/%s → lost |\n", lost.ID, appBase, lost.ID)
	fmt.Fprintf(&b, "| GENERATED (reserva) | `%s` | `%s` | %s/%s |\n", gen2.ID, gen2.AccessCode, appBase, gen2.ID)
	b.WriteString("| not_found | `ZZZZZZZZZZ` (inválido) ou `23456789ZZ` | — | " + appBase + "/23456789ZZ |\n\n")

	b.WriteString("## Links rápidos\n\n")
	fmt.Fprintf(&b, "- Front: %s\n", appBase)
	fmt.Fprintf(&b, "- Entrar: %s/entrar\n", appBase)
	fmt.Fprintf(&b, "- Cadastrar: %s/cadastrar\n", appBase)
	fmt.Fprintf(&b, "- Conta: %s/conta/pulseiras\n", appBase)
	fmt.Fprintf(&b, "- Perfil público: %s/%s/informations\n", appBase, activated.ID)
	fmt.Fprintf(&b, "- Suspendida: %s/%s/suspended\n", appBase, suspended.ID)
	fmt.Fprintf(&b, "- Perdida: %s/%s/lost\n", appBase, lost.ID)
	fmt.Fprintf(&b, "- Ativar: %s/%s/activate (código `%s`)\n\n", appBase, gen1.ID, gen1.AccessCode)

	b.WriteString("## Roteiro sugerido\n\n")
	b.WriteString("1. Abrir landing `/`.\n")
	b.WriteString("2. `/cadastrar` com `pendente.demo@hbtags.demo` / `Pendente@2026` → OTP.\n")
	b.WriteString("3. Voltar e **cadastrar de novo** o mesmo e-mail com senha `Pendente@2026b` (reenvio / update).\n")
	b.WriteString("4. Login com `cliente.demo@hbtags.demo` / `DemoCliente@2026` → lista de pulseiras.\n")
	b.WriteString("5. Abrir URLs GENERATED / ACTIVATED / SUSPENDED / LOST / not_found.\n")
	b.WriteString("6. Ativar a GENERATED com o access code; editar contato; opcional suspender a reserva.\n")
	return b.String()
}

func findRepoRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found from %s", wd)
		}
		dir = parent
	}
}

func loadDotEnv(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 {
			if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
		}
		if os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
	return nil
}
