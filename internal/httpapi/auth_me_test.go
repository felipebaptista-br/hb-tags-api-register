package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/felipebaptista-br/hb-tags-api-register/internal/mailer"
	"github.com/felipebaptista-br/hb-tags-api-register/internal/store"
)

func TestAuthActivateSuspend(t *testing.T) {
	pool := openTestPool(t)
	stub := &mailer.Stub{}
	handler := testHandlerMail(store.New(pool), stub)

	reg := perform(handler, http.MethodPost, "/api/auth/register", `{
		"name":"Ana","email":"ana@example.com","password":"senha-forte","consent":true
	}`, "")
	if reg.Code != http.StatusCreated {
		t.Fatalf("register %d %s", reg.Code, reg.Body.String())
	}
	msg, ok := stub.Last()
	if !ok || msg.Purpose != "email_verify" || len(msg.Code) != 6 {
		t.Fatalf("mail %#v", msg)
	}
	verify := perform(handler, http.MethodPost, "/api/auth/verify-email", `{
		"email":"ana@example.com","code":"`+msg.Code+`"
	}`, "")
	if verify.Code != http.StatusOK {
		t.Fatalf("verify %d %s", verify.Code, verify.Body.String())
	}
	var tokenBody struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(verify.Body.Bytes(), &tokenBody); err != nil || tokenBody.Token == "" {
		t.Fatal(err)
	}

	login := perform(handler, http.MethodPost, "/api/auth/login", `{
		"email":"ana@example.com","password":"senha-forte"
	}`, "")
	if login.Code != http.StatusOK {
		t.Fatalf("login %d", login.Code)
	}

	created := perform(handler, http.MethodPost, "/api/admin/tags", `{"quantity":1,"batch":"lote-auth"}`, "test-admin-key")
	if created.Code != http.StatusCreated {
		t.Fatalf("create %d %s", created.Code, created.Body.String())
	}
	var tags struct {
		Tags []struct {
			ID         string `json:"id"`
			AccessCode string `json:"access_code"`
		} `json:"tags"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &tags); err != nil || len(tags.Tags) != 1 {
		t.Fatal(err)
	}
	tagID := tags.Tags[0].ID
	access := tags.Tags[0].AccessCode

	if _, err := pool.Exec(context.Background(), `
		INSERT INTO category (slug, name, fields_schema)
		VALUES ('pet', 'Pets', '{"version":1,"fields":[]}'::jsonb)
	`); err != nil {
		t.Fatal(err)
	}

	activate := performAuth(handler, http.MethodPost, "/api/me/tags/"+tagID+"/activate", `{
		"access_code":"`+access+`",
		"category_slug":"pet",
		"profile_data":{"identity":{"display_name":"Rex"}}
	}`, "", tokenBody.Token)
	if activate.Code != http.StatusOK {
		t.Fatalf("activate %d %s", activate.Code, activate.Body.String())
	}

	list := performAuth(handler, http.MethodGet, "/api/me/tags", "", "", tokenBody.Token)
	if list.Code != http.StatusOK {
		t.Fatalf("list %d", list.Code)
	}

	patch := performAuth(handler, http.MethodPatch, "/api/me/tags/"+tagID, `{
		"profile_data":{"identity":{"display_name":"Max"}}
	}`, "", tokenBody.Token)
	if patch.Code != http.StatusOK {
		t.Fatalf("patch %d %s", patch.Code, patch.Body.String())
	}

	suspend := performAuth(handler, http.MethodPost, "/api/me/tags/"+tagID+"/suspend", "", "", tokenBody.Token)
	if suspend.Code != http.StatusOK {
		t.Fatalf("suspend %d %s", suspend.Code, suspend.Body.String())
	}
	resolve := perform(handler, http.MethodGet, "/api/tags/"+tagID+"/resolve", "", "")
	var payload map[string]string
	_ = json.Unmarshal(resolve.Body.Bytes(), &payload)
	if payload["action"] != "suspended" {
		t.Fatalf("resolve after suspend = %#v", payload)
	}
}
