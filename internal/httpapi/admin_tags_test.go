package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/felipebaptista-br/hb-tags-api-register/internal/auth"
	"github.com/felipebaptista-br/hb-tags-api-register/internal/ids"
	"github.com/felipebaptista-br/hb-tags-api-register/internal/store"
)

func TestCreateTagsUnauthorized(t *testing.T) {
	handler := testHandler(nil)
	for _, key := range []string{"", "wrong-key"} {
		rec := perform(handler, http.MethodPost, "/api/admin/tags", `{}`, key)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("key %q status = %d, want 401", key, rec.Code)
		}
		assertErrorCode(t, rec.Body.Bytes(), "unauthorized")
	}
}

func TestCreateTagsInvalidBody(t *testing.T) {
	handler := testHandler(nil)
	bodies := []string{
		``,
		`not-json`,
		`{"quantity":0}`,
		`{"quantity":1001}`,
		`{"quantity":-1}`,
		`{"batch":""}`,
		`{"batch":"` + strings.Repeat("a", 51) + `"}`,
	}
	for _, body := range bodies {
		rec := perform(handler, http.MethodPost, "/api/admin/tags", body, "test-admin-key")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %q status = %d, want 400; body %s", body, rec.Code, rec.Body.Bytes())
		}
		assertErrorCode(t, rec.Body.Bytes(), "invalid_body")
	}
}

func TestCreateTagsCreated(t *testing.T) {
	pool := openTestPool(t)
	handler := testHandler(store.New(pool))

	rec := perform(handler, http.MethodPost, "/api/admin/tags", `{"quantity":3,"batch":"lote-a"}`, "test-admin-key")
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.Bytes())
	}
	var created struct {
		Count int     `json:"count"`
		Batch *string `json:"batch"`
		Tags  []struct {
			ID         string `json:"id"`
			Status     string `json:"status"`
			URL        string `json:"url"`
			AccessCode string `json:"access_code"`
		} `json:"tags"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Count != 3 || len(created.Tags) != 3 {
		t.Fatalf("count = %d, tags = %d", created.Count, len(created.Tags))
	}
	if created.Batch == nil || *created.Batch != "lote-a" {
		t.Fatalf("batch = %v", created.Batch)
	}
	seen := map[string]struct{}{}
	for _, tag := range created.Tags {
		if !ids.Valid(tag.ID) {
			t.Fatalf("invalid id %s", tag.ID)
		}
		if tag.Status != "GENERATED" {
			t.Fatalf("status = %s", tag.Status)
		}
		if tag.URL != "https://app.example/"+tag.ID {
			t.Fatalf("url = %s", tag.URL)
		}
		if len(tag.AccessCode) != 8 {
			t.Fatalf("access_code = %q", tag.AccessCode)
		}
		seen[tag.ID] = struct{}{}
	}
	if len(seen) != 3 {
		t.Fatalf("unique ids = %d", len(seen))
	}

	empty := perform(handler, http.MethodPost, "/api/admin/tags", `{}`, "test-admin-key")
	if empty.Code != http.StatusCreated {
		t.Fatalf("empty body status = %d, body %s", empty.Code, empty.Body.Bytes())
	}
	var one struct {
		Count int     `json:"count"`
		Batch *string `json:"batch"`
	}
	if err := json.Unmarshal(empty.Body.Bytes(), &one); err != nil {
		t.Fatal(err)
	}
	if one.Count != 1 || one.Batch != nil {
		t.Fatalf("count = %d, batch = %v", one.Count, one.Batch)
	}
}

func TestCreateTagsDuplicateBatchConflict(t *testing.T) {
	pool := openTestPool(t)
	handler := testHandler(store.New(pool))

	first := perform(handler, http.MethodPost, "/api/admin/tags", `{"quantity":2,"batch":"lote-dup"}`, "test-admin-key")
	if first.Code != http.StatusCreated {
		t.Fatalf("first status = %d, body %s", first.Code, first.Body.Bytes())
	}
	second := perform(handler, http.MethodPost, "/api/admin/tags", `{"quantity":1,"batch":"lote-dup"}`, "test-admin-key")
	if second.Code != http.StatusConflict {
		t.Fatalf("second status = %d, body %s", second.Code, second.Body.Bytes())
	}
	assertErrorCode(t, second.Body.Bytes(), "conflict")

	a := perform(handler, http.MethodPost, "/api/admin/tags", `{}`, "test-admin-key")
	if a.Code != http.StatusCreated {
		t.Fatalf("empty first status = %d, body %s", a.Code, a.Body.Bytes())
	}
	b := perform(handler, http.MethodPost, "/api/admin/tags", `{}`, "test-admin-key")
	if b.Code != http.StatusCreated {
		t.Fatalf("empty second status = %d, body %s", b.Code, b.Body.Bytes())
	}
}

func TestInsertGeneratedTagsSkipsExistingIDs(t *testing.T) {
	pool := openTestPool(t)
	st := store.New(pool)
	ctx := context.Background()

	existing := "23456789AB"
	if _, err := pool.Exec(ctx, `INSERT INTO tag (id, batch) VALUES ($1, 'pre')`, existing); err != nil {
		t.Fatal(err)
	}

	fresh := []string{"23456789AC", "23456789AD", "23456789AE"}
	calls := 0
	gen := func(n int) ([]string, error) {
		calls++
		if calls == 1 {
			out := make([]string, 0, n)
			out = append(out, existing)
			for _, id := range fresh {
				if len(out) >= n {
					break
				}
				out = append(out, id)
			}
			for len(out) < n {
				more, err := ids.Generate(n - len(out))
				if err != nil {
					return nil, err
				}
				out = append(out, more...)
			}
			return out[:n], nil
		}
		return ids.Generate(n)
	}
	newCode := func() (string, error) {
		return auth.GenerateAccessCode(ids.Alphabet)
	}

	created, err := st.InsertGeneratedTags(ctx, 2, nil, gen, newCode, auth.HashSecret)
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 2 {
		t.Fatalf("created = %d", len(created))
	}
	seen := map[string]struct{}{}
	for _, tag := range created {
		if tag.ID == existing {
			t.Fatalf("returned existing id %s", tag.ID)
		}
		if !ids.Valid(tag.ID) {
			t.Fatalf("invalid id %s", tag.ID)
		}
		if _, ok := seen[tag.ID]; ok {
			t.Fatalf("duplicate id %s", tag.ID)
		}
		seen[tag.ID] = struct{}{}
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM tag WHERE id = $1`, existing).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("existing row count = %d", count)
	}
}

func TestAdminTagReset(t *testing.T) {
	pool := openTestPool(t)
	handler := testHandler(store.New(pool))

	created := perform(handler, http.MethodPost, "/api/admin/tags", `{"quantity":1,"batch":"lote-reset"}`, "test-admin-key")
	if created.Code != http.StatusCreated {
		t.Fatalf("create %d %s", created.Code, created.Body.Bytes())
	}
	var tags struct {
		Tags []struct {
			ID string `json:"id"`
		} `json:"tags"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &tags); err != nil || len(tags.Tags) != 1 {
		t.Fatal(err)
	}
	tagID := tags.Tags[0].ID

	unauthorized := perform(handler, http.MethodPost, "/api/admin/tags/"+tagID+"/reset", "", "")
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d", unauthorized.Code)
	}
	assertErrorCode(t, unauthorized.Body.Bytes(), "unauthorized")

	invalid := perform(handler, http.MethodPost, "/api/admin/tags/not-a-valid/reset", "", "test-admin-key")
	if invalid.Code != http.StatusNotFound {
		t.Fatalf("invalid id status = %d", invalid.Code)
	}
	assertErrorCode(t, invalid.Body.Bytes(), "not_found")

	already := perform(handler, http.MethodPost, "/api/admin/tags/"+tagID+"/reset", "", "test-admin-key")
	if already.Code != http.StatusConflict {
		t.Fatalf("already generated status = %d %s", already.Code, already.Body.Bytes())
	}
	assertErrorCode(t, already.Body.Bytes(), "conflict")

	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		INSERT INTO category (slug, name, fields_schema)
		VALUES ('pet', 'Pets', '{"version":1,"fields":[]}'::jsonb)
		ON CONFLICT (slug) DO NOTHING
	`); err != nil {
		t.Fatal(err)
	}
	var categoryID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM category WHERE slug = 'pet'`).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	var userID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO "user" (name, email, password_hash, email_verified_at, consent_at)
		VALUES ('Reset', 'reset-tag@example.com', 'hash', now(), now())
		RETURNING id::text
	`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE tag
		SET status = 'ACTIVATED',
		    user_id = $2::uuid,
		    category_id = $3::uuid,
		    profile_data = '{"identity":{"display_name":"Rex"}}'::jsonb,
		    activated_at = now()
		WHERE id = $1
	`, tagID, userID, categoryID); err != nil {
		t.Fatal(err)
	}

	reset := perform(handler, http.MethodPost, "/api/admin/tags/"+tagID+"/reset", "", "test-admin-key")
	if reset.Code != http.StatusOK {
		t.Fatalf("reset %d %s", reset.Code, reset.Body.Bytes())
	}
	var body struct {
		ID     string  `json:"id"`
		Status string  `json:"status"`
		Batch  *string `json:"batch"`
		URL    string  `json:"url"`
	}
	if err := json.Unmarshal(reset.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.ID != tagID || body.Status != "GENERATED" {
		t.Fatalf("reset body = %#v", body)
	}
	if body.Batch == nil || *body.Batch != "lote-reset" {
		t.Fatalf("batch = %v", body.Batch)
	}

	resolve := perform(handler, http.MethodGet, "/api/tags/"+tagID+"/resolve", "", "")
	var payload map[string]string
	if err := json.Unmarshal(resolve.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["action"] != "activate" {
		t.Fatalf("resolve after reset = %#v", payload)
	}

	second := perform(handler, http.MethodPost, "/api/admin/tags/"+tagID+"/reset", "", "test-admin-key")
	if second.Code != http.StatusConflict {
		t.Fatalf("second reset status = %d %s", second.Code, second.Body.Bytes())
	}
	assertErrorCode(t, second.Body.Bytes(), "conflict")

	missing := perform(handler, http.MethodPost, "/api/admin/tags/23456789ZZ/reset", "", "test-admin-key")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d", missing.Code)
	}
	assertErrorCode(t, missing.Body.Bytes(), "not_found")
}

func TestUnknownRouteIsJSON(t *testing.T) {
	rec := perform(testHandler(nil), http.MethodGet, "/missing", "", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
	assertErrorCode(t, rec.Body.Bytes(), "not_found")
}

func assertErrorCode(t *testing.T, body []byte, code string) {
	t.Helper()
	var payload map[string]string
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("error json: %v; body %s", err, body)
	}
	if payload["error"] != code {
		t.Fatalf("error = %q, want %q", payload["error"], code)
	}
}
