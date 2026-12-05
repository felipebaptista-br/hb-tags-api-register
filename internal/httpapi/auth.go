package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/felipebaptista-br/hb-tags-api-register/internal/auth"
	"github.com/felipebaptista-br/hb-tags-api-register/internal/store"
)

const (
	maxAuthBody       = 4096
	maxMeBody         = 65536
	emailCodeTTL      = 15 * time.Minute
	minPasswordLength = 8
	maxPasswordLength = 72
)

var (
	emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	phonePattern = regexp.MustCompile(`^\+[1-9]\d{6,14}$`)
)

func (a *api) register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req struct {
		Name     string  `json:"name"`
		Email    string  `json:"email"`
		Phone    *string `json:"phone"`
		Password string  `json:"password"`
		Consent  bool    `json:"consent"`
	}
	if !decodeJSONBody(w, r, &req) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	name := strings.TrimSpace(req.Name)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if name == "" || utf8.RuneCountInString(name) > 120 || !emailPattern.MatchString(email) || len(email) > 254 {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	if !validPassword(req.Password) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	if !req.Consent {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	var phone *string
	if req.Phone != nil {
		p := strings.TrimSpace(*req.Phone)
		if p == "" {
			phone = nil
		} else if !phonePattern.MatchString(p) {
			writeError(w, http.StatusBadRequest, "invalid_body")
			return
		} else {
			phone = &p
		}
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		a.logger.Error("register_hash", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	now := time.Now().UTC()
	consentAt := now
	user, err := a.store.CreateUser(r.Context(), name, email, phone, hash, &consentAt)
	if err != nil {
		if errors.Is(err, store.ErrEmailTaken) {
			existing, found, lookupErr := a.store.UserByEmail(r.Context(), email)
			if lookupErr != nil {
				a.logger.Error("register", "request_id", requestIDFrom(r.Context()), "err", lookupErr)
				writeError(w, http.StatusInternalServerError, "internal")
				return
			}
			if !found || existing.EmailVerifiedAt != nil {
				writeError(w, http.StatusConflict, "email_taken")
				return
			}
			user, err = a.store.UpdateUnverifiedUser(r.Context(), existing.ID, name, phone, hash, &consentAt)
			if err != nil {
				if errors.Is(err, store.ErrConflict) {
					writeError(w, http.StatusConflict, "email_taken")
					return
				}
				a.logger.Error("register", "request_id", requestIDFrom(r.Context()), "err", err)
				writeError(w, http.StatusInternalServerError, "internal")
				return
			}
		} else {
			a.logger.Error("register", "request_id", requestIDFrom(r.Context()), "err", err)
			writeError(w, http.StatusInternalServerError, "internal")
			return
		}
	}
	if err := a.sendChallenge(r, user.ID, user.Email, "email_verify"); err != nil {
		a.logger.Error("register_mail", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":    user.ID,
		"email": user.Email,
	})
}

func (a *api) verifyEmail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if !decodeJSONBody(w, r, &req) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	code := strings.TrimSpace(req.Code)
	if !emailPattern.MatchString(email) || len(code) != 6 {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	user, found, err := a.store.UserByEmail(r.Context(), email)
	if err != nil {
		a.logger.Error("verify_email", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if !found {
		writeError(w, http.StatusUnauthorized, "invalid_code")
		return
	}
	now := time.Now().UTC()
	if err := a.store.ConsumeEmailChallenge(r.Context(), user.ID, "email_verify", code, auth.CheckSecret, now); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "invalid_code")
			return
		}
		a.logger.Error("verify_email", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if err := a.store.MarkEmailVerified(r.Context(), user.ID, now); err != nil {
		a.logger.Error("verify_email", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	token, err := auth.IssueToken(a.cfg.JWTSecret, user.ID, now)
	if err != nil {
		a.logger.Error("verify_email_jwt", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (a *api) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSONBody(w, r, &req) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !emailPattern.MatchString(email) || req.Password == "" {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	user, found, err := a.store.UserByEmail(r.Context(), email)
	if err != nil {
		a.logger.Error("login", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if !found || user.EmailVerifiedAt == nil || !auth.CheckPassword(user.PasswordHash, req.Password) {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	token, err := auth.IssueToken(a.cfg.JWTSecret, user.ID, time.Now().UTC())
	if err != nil {
		a.logger.Error("login_jwt", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (a *api) passwordForgot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if !decodeJSONBody(w, r, &req) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !emailPattern.MatchString(email) || len(email) > 254 {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	user, found, err := a.store.UserByEmail(r.Context(), email)
	if err != nil {
		a.logger.Error("password_forgot", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if !found || user.EmailVerifiedAt == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := a.sendChallenge(r, user.ID, user.Email, "password_reset"); err != nil {
		a.logger.Error("password_forgot_mail", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) passwordReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req struct {
		Email       string `json:"email"`
		Code        string `json:"code"`
		NewPassword string `json:"new_password"`
	}
	if !decodeJSONBody(w, r, &req) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	code := strings.TrimSpace(req.Code)
	if !emailPattern.MatchString(email) || len(code) != 6 || !validPassword(req.NewPassword) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	user, found, err := a.store.UserByEmail(r.Context(), email)
	if err != nil {
		a.logger.Error("password_reset", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if !found || user.EmailVerifiedAt == nil {
		writeError(w, http.StatusUnauthorized, "invalid_code")
		return
	}
	now := time.Now().UTC()
	if err := a.store.ConsumeEmailChallenge(r.Context(), user.ID, "password_reset", code, auth.CheckSecret, now); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "invalid_code")
			return
		}
		a.logger.Error("password_reset", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		a.logger.Error("password_reset_hash", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if err := a.store.UpdatePasswordHash(r.Context(), user.ID, hash); err != nil {
		a.logger.Error("password_reset", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	token, err := auth.IssueToken(a.cfg.JWTSecret, user.ID, now)
	if err != nil {
		a.logger.Error("password_reset_jwt", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (a *api) passwordChangeRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	userID, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	user, found, err := a.store.UserByID(r.Context(), userID)
	if err != nil || !found {
		if err != nil {
			a.logger.Error("password_change_request", "request_id", requestIDFrom(r.Context()), "err", err)
		}
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if err := a.sendChallenge(r, user.ID, user.Email, "password_change"); err != nil {
		a.logger.Error("password_change_mail", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) passwordChange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	userID, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		Code            string `json:"code"`
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !decodeJSONBody(w, r, &req) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	code := strings.TrimSpace(req.Code)
	if len(code) != 6 || !validPassword(req.NewPassword) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	user, found, err := a.store.UserByID(r.Context(), userID)
	if err != nil || !found {
		if err != nil {
			a.logger.Error("password_change", "request_id", requestIDFrom(r.Context()), "err", err)
		}
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if !auth.CheckPassword(user.PasswordHash, req.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	now := time.Now().UTC()
	if err := a.store.ConsumeEmailChallenge(r.Context(), user.ID, "password_change", code, auth.CheckSecret, now); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "invalid_code")
			return
		}
		a.logger.Error("password_change", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		a.logger.Error("password_change_hash", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if err := a.store.UpdatePasswordHash(r.Context(), user.ID, hash); err != nil {
		a.logger.Error("password_change", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) sendChallenge(r *http.Request, userID, email, purpose string) error {
	code, err := auth.GenerateEmailCode()
	if err != nil {
		return err
	}
	hash, err := auth.HashSecret(code)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	expires := now.Add(emailCodeTTL)
	challengeID, err := a.store.CreateEmailChallenge(r.Context(), userID, purpose, hash, expires)
	if err != nil {
		return err
	}
	if err := a.mailer.SendCode(r.Context(), email, purpose, code); err != nil {
		_ = a.store.InvalidateEmailChallenge(r.Context(), challengeID, now)
		return err
	}
	return nil
}

func (a *api) verifyEmailResend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if !decodeJSONBody(w, r, &req) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !emailPattern.MatchString(email) || len(email) > 254 {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	user, found, err := a.store.UserByEmail(r.Context(), email)
	if err != nil {
		a.logger.Error("verify_email_resend", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if !found || user.EmailVerifiedAt != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := a.sendChallenge(r, user.ID, user.Email, "email_verify"); err != nil {
		a.logger.Error("verify_email_resend_mail", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) requireUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	userID, err := auth.ParseToken(a.cfg.JWTSecret, token, time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return "", false
	}
	return userID, true
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	return decodeJSONBodyLimit(w, r, dst, maxAuthBody)
}

func decodeJSONBodyLimit(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes))
	if err := dec.Decode(dst); err != nil {
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return false
	}
	return true
}

func validPassword(password string) bool {
	n := utf8.RuneCountInString(password)
	return n >= minPasswordLength && n <= maxPasswordLength
}
