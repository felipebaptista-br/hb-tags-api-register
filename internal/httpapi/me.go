package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/felipebaptista-br/hb-tags-api-register/internal/auth"
	"github.com/felipebaptista-br/hb-tags-api-register/internal/ids"
	"github.com/felipebaptista-br/hb-tags-api-register/internal/store"
)

func (a *api) meTags(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		a.listMyTags(w, r, userID)
	default:
		methodNotAllowed(w)
	}
}

func (a *api) meTag(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !ids.Valid(id) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	switch r.Method {
	case http.MethodGet:
		a.getMyTag(w, r, userID, id)
	case http.MethodPatch:
		a.patchMyTag(w, r, userID, id)
	default:
		methodNotAllowed(w)
	}
}

func (a *api) meTagActivate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	userID, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !ids.Valid(id) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var req struct {
		AccessCode   string          `json:"access_code"`
		CategorySlug string          `json:"category_slug"`
		ProfileData  json.RawMessage `json:"profile_data"`
	}
	if !decodeJSONBody(w, r, &req) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	accessCode := strings.TrimSpace(req.AccessCode)
	slug := strings.TrimSpace(req.CategorySlug)
	if accessCode == "" || slug == "" || len(req.ProfileData) == 0 || !json.Valid(req.ProfileData) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	var profileObj map[string]any
	if err := json.Unmarshal(req.ProfileData, &profileObj); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	tag, found, err := a.store.TagForActivation(r.Context(), id)
	if err != nil {
		a.logger.Error("activate", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if !found || tag.Status != "GENERATED" {
		writeError(w, http.StatusConflict, "conflict")
		return
	}
	if tag.PinHash == nil || *tag.PinHash == "" {
		writeError(w, http.StatusConflict, "access_code_missing")
		return
	}
	if !auth.CheckSecret(*tag.PinHash, accessCode) {
		writeError(w, http.StatusUnauthorized, "invalid_access_code")
		return
	}
	category, found, err := a.store.CategoryBySlug(r.Context(), slug)
	if err != nil {
		a.logger.Error("activate", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if !found {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	if err := a.store.ActivateTag(r.Context(), id, userID, category.ID, req.ProfileData, time.Now().UTC()); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "conflict")
			return
		}
		a.logger.Error("activate", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"id":     id,
		"status": "ACTIVATED",
	})
}

func (a *api) meTagSuspend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	userID, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !ids.Valid(id) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err := a.store.SuspendOwnerTag(r.Context(), userID, id); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "conflict")
			return
		}
		a.logger.Error("suspend", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"id":     id,
		"status": "SUSPENDED",
	})
}

func (a *api) listMyTags(w http.ResponseWriter, r *http.Request, userID string) {
	rows, err := a.store.ListTagsByUser(r.Context(), userID)
	if err != nil {
		a.logger.Error("list_my_tags", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	tags := make([]ownerTagJSON, 0, len(rows))
	for _, row := range rows {
		tags = append(tags, toOwnerTagJSON(row, a.tagURL(row.ID)))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tags": tags})
}

func (a *api) getMyTag(w http.ResponseWriter, r *http.Request, userID, id string) {
	tag, found, err := a.store.OwnerTagByID(r.Context(), userID, id)
	if err != nil {
		a.logger.Error("get_my_tag", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, toOwnerTagJSON(tag, a.tagURL(tag.ID)))
}

func (a *api) patchMyTag(w http.ResponseWriter, r *http.Request, userID, id string) {
	var req struct {
		CategorySlug *string          `json:"category_slug"`
		ProfileData  *json.RawMessage `json:"profile_data"`
	}
	if !decodeJSONBody(w, r, &req) {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	if req.CategorySlug == nil && req.ProfileData == nil {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	var categoryID *string
	if req.CategorySlug != nil {
		slug := strings.TrimSpace(*req.CategorySlug)
		cat, found, err := a.store.CategoryBySlug(r.Context(), slug)
		if err != nil {
			a.logger.Error("patch_my_tag", "request_id", requestIDFrom(r.Context()), "err", err)
			writeError(w, http.StatusInternalServerError, "internal")
			return
		}
		if !found {
			writeError(w, http.StatusBadRequest, "invalid_body")
			return
		}
		categoryID = &cat.ID
	}
	if req.ProfileData != nil {
		if !json.Valid(*req.ProfileData) {
			writeError(w, http.StatusBadRequest, "invalid_body")
			return
		}
		var obj map[string]any
		if err := json.Unmarshal(*req.ProfileData, &obj); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_body")
			return
		}
	}
	if err := a.store.UpdateOwnerTag(r.Context(), userID, id, categoryID, req.ProfileData); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "conflict")
			return
		}
		a.logger.Error("patch_my_tag", "request_id", requestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	tag, found, err := a.store.OwnerTagByID(r.Context(), userID, id)
	if err != nil || !found {
		if err != nil {
			a.logger.Error("patch_my_tag", "request_id", requestIDFrom(r.Context()), "err", err)
		}
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, toOwnerTagJSON(tag, a.tagURL(tag.ID)))
}

type ownerTagJSON struct {
	ID        string          `json:"id"`
	Status    string          `json:"status"`
	Batch     *string         `json:"batch"`
	URL       string          `json:"url"`
	Category  *categoryBrief  `json:"category,omitempty"`
	Profile   json.RawMessage `json:"profile,omitempty"`
	Activated *time.Time      `json:"activated_at,omitempty"`
}

func toOwnerTagJSON(row store.OwnerTag, url string) ownerTagJSON {
	out := ownerTagJSON{
		ID:        row.ID,
		Status:    row.Status,
		Batch:     row.Batch,
		URL:       url,
		Activated: row.ActivatedAt,
	}
	if row.CategorySlug != nil && row.CategoryName != nil {
		out.Category = &categoryBrief{Slug: *row.CategorySlug, Name: *row.CategoryName}
	}
	if len(row.ProfileData) > 0 {
		out.Profile = json.RawMessage(row.ProfileData)
	}
	return out
}
