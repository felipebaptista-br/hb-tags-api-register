package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// OwnerTag is a tag owned by a user, for list and detail.
type OwnerTag struct {
	ID           string
	Status       string
	Batch        *string
	CategorySlug *string
	CategoryName *string
	FieldsSchema []byte
	ProfileData  []byte
	ActivatedAt  *time.Time
	CreatedAt    time.Time
}

// TagForActivation holds fields needed to activate a GENERATED tag.
type TagForActivation struct {
	ID      string
	Status  string
	PinHash *string
}

// ListTagsByUser returns tags for the owner.
func (s *Store) ListTagsByUser(ctx context.Context, userID string) ([]OwnerTag, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT t.id, t.status::text, t.batch, c.slug, c.name, c.fields_schema, t.profile_data, t.activated_at, t.created_at
		FROM tag t
		LEFT JOIN category c ON c.id = t.category_id
		WHERE t.user_id = $1::uuid
		ORDER BY t.created_at, t.id
	`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[OwnerTag])
}

// OwnerTagByID loads a tag owned by userID.
func (s *Store) OwnerTagByID(ctx context.Context, userID, tagID string) (OwnerTag, bool, error) {
	var t OwnerTag
	err := s.pool.QueryRow(ctx, `
		SELECT t.id, t.status::text, t.batch, c.slug, c.name, c.fields_schema, t.profile_data, t.activated_at, t.created_at
		FROM tag t
		LEFT JOIN category c ON c.id = t.category_id
		WHERE t.id = $1 AND t.user_id = $2::uuid
	`, tagID, userID).Scan(
		&t.ID, &t.Status, &t.Batch, &t.CategorySlug, &t.CategoryName, &t.FieldsSchema, &t.ProfileData, &t.ActivatedAt, &t.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return OwnerTag{}, false, nil
	}
	if err != nil {
		return OwnerTag{}, false, err
	}
	return t, true, nil
}

// TagForActivation loads a tag by id for the activate flow.
func (s *Store) TagForActivation(ctx context.Context, tagID string) (TagForActivation, bool, error) {
	var t TagForActivation
	err := s.pool.QueryRow(ctx, `
		SELECT id, status::text, pin_hash FROM tag WHERE id = $1
	`, tagID).Scan(&t.ID, &t.Status, &t.PinHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return TagForActivation{}, false, nil
	}
	if err != nil {
		return TagForActivation{}, false, err
	}
	return t, true, nil
}

// CategoryBySlug returns an active category.
func (s *Store) CategoryBySlug(ctx context.Context, slug string) (Category, bool, error) {
	var c Category
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, slug, name, fields_schema
		FROM category WHERE slug = $1 AND active
	`, slug).Scan(&c.ID, &c.Slug, &c.Name, &c.FieldsSchema)
	if errors.Is(err, pgx.ErrNoRows) {
		return Category{}, false, nil
	}
	if err != nil {
		return Category{}, false, err
	}
	return c, true, nil
}

// ActivateTag binds a GENERATED tag to a user.
func (s *Store) ActivateTag(ctx context.Context, tagID, userID, categoryID string, profile json.RawMessage, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE tag
		SET status = 'ACTIVATED',
		    user_id = $2::uuid,
		    category_id = $3::uuid,
		    profile_data = $4::jsonb,
		    activated_at = $5
		WHERE id = $1 AND status = 'GENERATED' AND user_id IS NULL
	`, tagID, userID, categoryID, []byte(profile), at)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return nil
}

// UpdateOwnerTag updates profile and/or category for an ACTIVATED tag owned by the user.
func (s *Store) UpdateOwnerTag(ctx context.Context, userID, tagID string, categoryID *string, profile *json.RawMessage) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE tag
		SET category_id = COALESCE($3::uuid, category_id),
		    profile_data = COALESCE($4::jsonb, profile_data)
		WHERE id = $1 AND user_id = $2::uuid AND status = 'ACTIVATED'
	`, tagID, userID, categoryID, nullableJSON(profile))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return nil
}

// SuspendOwnerTag sets SUSPENDED. Irreversible for the owner (admin can reset).
func (s *Store) SuspendOwnerTag(ctx context.Context, userID, tagID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE tag SET status = 'SUSPENDED'
		WHERE id = $1 AND user_id = $2::uuid AND status = 'ACTIVATED'
	`, tagID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return nil
}

// ResetTagByID clears ownership and profile, returning the tag to GENERATED.
// Keeps id, batch, pin_hash and created_at. ErrNotFound if missing; ErrConflict if already GENERATED.
func (s *Store) ResetTagByID(ctx context.Context, tagID string) (ListedTag, error) {
	var out ListedTag
	err := s.pool.QueryRow(ctx, `
		UPDATE tag
		SET status = 'GENERATED',
		    user_id = NULL,
		    category_id = NULL,
		    profile_data = NULL,
		    activated_at = NULL
		WHERE id = $1 AND status <> 'GENERATED'
		RETURNING id, status::text, batch
	`, tagID).Scan(&out.ID, &out.Status, &out.Batch)
	if err == nil {
		return out, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ListedTag{}, err
	}
	status, found, err := s.TagStatus(ctx, tagID)
	if err != nil {
		return ListedTag{}, err
	}
	if !found {
		return ListedTag{}, ErrNotFound
	}
	if status == "GENERATED" {
		return ListedTag{}, ErrConflict
	}
	return ListedTag{}, ErrConflict
}

func nullableJSON(profile *json.RawMessage) any {
	if profile == nil {
		return nil
	}
	return []byte(*profile)
}
