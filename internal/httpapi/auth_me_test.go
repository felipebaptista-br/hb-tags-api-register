package httpapi

import (
	"context"
	"encoding/json"
	"errors"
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

	if _, err := pool.Exec(context.Background(), `
		INSERT INTO category (slug, name, fields_schema)
		VALUES ('pet', 'Pets', '{"version":1,"fields":[]}'::jsonb)
	`); err != nil {
		t.Fatal(err)
	}

	activate := performAuth(handler, http.MethodPost, "/api/me/tags/"+tagID+"/activate", `{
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

func TestPasswordReset(t *testing.T) {
	pool := openTestPool(t)
	stub := &mailer.Stub{}
	handler := testHandlerMail(store.New(pool), stub)

	reg := perform(handler, http.MethodPost, "/api/auth/register", `{
		"name":"Ana","email":"ana-reset@example.com","password":"senha-forte","consent":true
	}`, "")
	if reg.Code != http.StatusCreated {
		t.Fatalf("register %d %s", reg.Code, reg.Body.String())
	}
	verifyMsg, ok := stub.Last()
	if !ok {
		t.Fatal("missing verify code")
	}
	verify := perform(handler, http.MethodPost, "/api/auth/verify-email", `{
		"email":"ana-reset@example.com","code":"`+verifyMsg.Code+`"
	}`, "")
	if verify.Code != http.StatusOK {
		t.Fatalf("verify %d %s", verify.Code, verify.Body.String())
	}

	unknown := perform(handler, http.MethodPost, "/api/auth/password/forgot", `{
		"email":"ninguem@example.com"
	}`, "")
	if unknown.Code != http.StatusNoContent {
		t.Fatalf("unknown forgot %d %s", unknown.Code, unknown.Body.String())
	}
	if last, ok := stub.Last(); !ok || last.Purpose != "email_verify" || last.Code != verifyMsg.Code {
		t.Fatalf("unknown forgot sent mail %#v", last)
	}

	forgot := perform(handler, http.MethodPost, "/api/auth/password/forgot", `{
		"email":"ana-reset@example.com"
	}`, "")
	if forgot.Code != http.StatusNoContent {
		t.Fatalf("forgot %d %s", forgot.Code, forgot.Body.String())
	}
	resetMsg, ok := stub.Last()
	if !ok || resetMsg.Purpose != "password_reset" || len(resetMsg.Code) != 6 {
		t.Fatalf("reset mail %#v", resetMsg)
	}

	badCode := "000000"
	if resetMsg.Code == badCode {
		badCode = "111111"
	}
	bad := perform(handler, http.MethodPost, "/api/auth/password/reset", `{
		"email":"ana-reset@example.com","code":"`+badCode+`","new_password":"senha-nova"
	}`, "")
	if bad.Code != http.StatusUnauthorized {
		t.Fatalf("bad reset %d %s", bad.Code, bad.Body.String())
	}

	reset := perform(handler, http.MethodPost, "/api/auth/password/reset", `{
		"email":"ana-reset@example.com","code":"`+resetMsg.Code+`","new_password":"senha-nova"
	}`, "")
	if reset.Code != http.StatusOK {
		t.Fatalf("reset %d %s", reset.Code, reset.Body.String())
	}
	var tokenBody struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(reset.Body.Bytes(), &tokenBody); err != nil || tokenBody.Token == "" {
		t.Fatal(err)
	}

	oldLogin := perform(handler, http.MethodPost, "/api/auth/login", `{
		"email":"ana-reset@example.com","password":"senha-forte"
	}`, "")
	if oldLogin.Code != http.StatusUnauthorized {
		t.Fatalf("old login %d", oldLogin.Code)
	}
	newLogin := perform(handler, http.MethodPost, "/api/auth/login", `{
		"email":"ana-reset@example.com","password":"senha-nova"
	}`, "")
	if newLogin.Code != http.StatusOK {
		t.Fatalf("new login %d %s", newLogin.Code, newLogin.Body.String())
	}
}

func TestVerifyEmailResendAndMailFailure(t *testing.T) {
	pool := openTestPool(t)
	stub := &mailer.Stub{}
	handler := testHandlerMail(store.New(pool), stub)
	ctx := context.Background()

	unknown := perform(handler, http.MethodPost, "/api/auth/verify-email/resend", `{
		"email":"sumido@example.com"
	}`, "")
	if unknown.Code != http.StatusNoContent {
		t.Fatalf("unknown resend %d %s", unknown.Code, unknown.Body.String())
	}
	if _, ok := stub.Last(); ok {
		t.Fatal("unknown resend should not send mail")
	}

	reg := perform(handler, http.MethodPost, "/api/auth/register", `{
		"name":"Bia","email":"bia-resend@example.com","password":"senha-forte","consent":true
	}`, "")
	if reg.Code != http.StatusCreated {
		t.Fatalf("register %d %s", reg.Code, reg.Body.String())
	}
	first, ok := stub.Last()
	if !ok || first.Purpose != "email_verify" {
		t.Fatalf("first mail %#v", first)
	}

	resend := perform(handler, http.MethodPost, "/api/auth/verify-email/resend", `{
		"email":"bia-resend@example.com"
	}`, "")
	if resend.Code != http.StatusNoContent {
		t.Fatalf("resend %d %s", resend.Code, resend.Body.String())
	}
	second, ok := stub.Last()
	if !ok || second.Purpose != "email_verify" || second.Code == first.Code {
		t.Fatalf("second mail %#v first %#v", second, first)
	}

	oldCode := perform(handler, http.MethodPost, "/api/auth/verify-email", `{
		"email":"bia-resend@example.com","code":"`+first.Code+`"
	}`, "")
	if oldCode.Code != http.StatusUnauthorized {
		t.Fatalf("old code %d %s", oldCode.Code, oldCode.Body.String())
	}

	stub.FailErr = errors.New("mail boom")
	failReg := perform(handler, http.MethodPost, "/api/auth/register", `{
		"name":"Bia","email":"bia-fail@example.com","password":"senha-forte","consent":true
	}`, "")
	if failReg.Code != http.StatusInternalServerError {
		t.Fatalf("fail register %d %s", failReg.Code, failReg.Body.String())
	}
	var open int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM email_challenge c
		JOIN "user" u ON u.id = c.user_id
		WHERE u.email = 'bia-fail@example.com' AND c.purpose = 'email_verify' AND c.consumed_at IS NULL
	`).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if open != 0 {
		t.Fatalf("open challenges after mail fail = %d", open)
	}
}
