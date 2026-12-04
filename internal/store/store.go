package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrIDGenerationFailed means a batch could not be filled after the retry limit.
var ErrIDGenerationFailed = errors.New("id_generation_failed")

const idInsertAttempts = 5

// Store runs the SQL for the MVP endpoints.
type Store struct {
	pool *pgxpool.Pool
}

// New wraps a connection pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Ping checks that the database accepts a connection.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// GeneratedTag is a row created by the admin batch insert.
type GeneratedTag struct {
	ID         string
	Status     string
	AccessCode string // plaintext, only available at creation or backfill
}

// AccessCodeHasher turns a plaintext access code into pin_hash.
type AccessCodeHasher func(code string) (string, error)

// AccessCodeGenerator produces plaintext access codes.
type AccessCodeGenerator func() (string, error)

// ListedTag is a tag row safe to return from the admin list.
type ListedTag struct {
	ID     string
	Status string
	Batch  *string
}

// ActivatedTag is an activated tag joined to its category.
type ActivatedTag struct {
	ID           string
	Slug         string
	Name         string
	FieldsSchema []byte
	ProfileData  []byte
}

// Category is an active category row.
type Category struct {
	ID           string
	Slug         string
	Name         string
	FieldsSchema []byte
}

// IDGenerator produces distinct candidate tag ids.
type IDGenerator func(n int) ([]string, error)

// InsertGeneratedTags inserts quantity rows with status GENERATED inside one transaction.
// Each row gets a pin_hash from a fresh access code. Plaintext codes are returned once.
// A non-nil batch that already exists on any tag returns ErrConflict.
// Candidate ids that already exist are filtered out before insert; ON CONFLICT (id)
// covers races. After idInsertAttempts the transaction rolls back if the batch is incomplete.
func (s *Store) InsertGeneratedTags(ctx context.Context, quantity int, batch *string, generate IDGenerator, newCode AccessCodeGenerator, hash AccessCodeHasher) ([]GeneratedTag, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if batch != nil {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, *batch); err != nil {
			return nil, err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tag WHERE batch = $1)`, *batch).Scan(&exists); err != nil {
			return nil, err
		}
		if exists {
			return nil, ErrConflict
		}
	}

	created := make([]GeneratedTag, 0, quantity)
	seen := make(map[string]struct{}, quantity)
	for attempt := 0; attempt < idInsertAttempts && len(created) < quantity; attempt++ {
		need := quantity - len(created)
		ids, err := uniqueNewTagIDs(ctx, tx, generate, need, seen)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			continue
		}
		codes := make([]string, len(ids))
		hashes := make([]string, len(ids))
		for i := range ids {
			code, err := newCode()
			if err != nil {
				return nil, err
			}
			h, err := hash(code)
			if err != nil {
				return nil, err
			}
			codes[i] = code
			hashes[i] = h
		}
		rows, err := tx.Query(ctx, `
			INSERT INTO tag (id, batch, pin_hash)
			SELECT t.id, $2, t.pin_hash
			FROM unnest($1::text[], $3::text[]) AS t(id, pin_hash)
			ON CONFLICT (id) DO NOTHING
			RETURNING id, status::text, pin_hash
		`, ids, batch, hashes)
		if err != nil {
			return nil, err
		}
		type inserted struct {
			ID      string
			Status  string
			PinHash string
		}
		got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[inserted])
		if err != nil {
			return nil, err
		}
		byID := make(map[string]string, len(ids))
		for i, id := range ids {
			byID[id] = codes[i]
		}
		for _, row := range got {
			if _, ok := seen[row.ID]; ok {
				continue
			}
			seen[row.ID] = struct{}{}
			created = append(created, GeneratedTag{
				ID:         row.ID,
				Status:     row.Status,
				AccessCode: byID[row.ID],
			})
		}
	}
	if len(created) < quantity {
		return nil, ErrIDGenerationFailed
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return created, nil
}

// uniqueNewTagIDs returns up to need ids that are not in reserved and not already in tag.
func uniqueNewTagIDs(ctx context.Context, tx pgx.Tx, generate IDGenerator, need int, reserved map[string]struct{}) ([]string, error) {
	out := make([]string, 0, need)
	local := make(map[string]struct{}, need)
	for attempt := 0; attempt < idInsertAttempts && len(out) < need; attempt++ {
		candidates, err := generate(need - len(out))
		if err != nil {
			return nil, err
		}
		filtered := make([]string, 0, len(candidates))
		for _, id := range candidates {
			if _, ok := reserved[id]; ok {
				continue
			}
			if _, ok := local[id]; ok {
				continue
			}
			filtered = append(filtered, id)
		}
		if len(filtered) == 0 {
			continue
		}
		existing, err := existingTagIDs(ctx, tx, filtered)
		if err != nil {
			return nil, err
		}
		for _, id := range filtered {
			if _, ok := existing[id]; ok {
				continue
			}
			local[id] = struct{}{}
			out = append(out, id)
			if len(out) == need {
				break
			}
		}
	}
	return out, nil
}

func existingTagIDs(ctx context.Context, tx pgx.Tx, ids []string) (map[string]struct{}, error) {
	rows, err := tx.Query(ctx, `SELECT id FROM tag WHERE id = ANY($1::text[])`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]struct{}, len(ids))
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = struct{}{}
	}
	return out, rows.Err()
}

// AssignAccessCodes sets pin_hash on GENERATED tags that still lack one.
func (s *Store) AssignAccessCodes(ctx context.Context, batch *string, newCode AccessCodeGenerator, hash AccessCodeHasher) ([]GeneratedTag, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT id FROM tag
		WHERE status = 'GENERATED' AND pin_hash IS NULL
		  AND ($1::text IS NULL OR batch = $1)
		ORDER BY created_at, id
		FOR UPDATE
	`, batch)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := make([]GeneratedTag, 0, len(ids))
	for _, id := range ids {
		code, err := newCode()
		if err != nil {
			return nil, err
		}
		h, err := hash(code)
		if err != nil {
			return nil, err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE tag SET pin_hash = $2
			WHERE id = $1 AND status = 'GENERATED' AND pin_hash IS NULL
		`, id, h)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 1 {
			out = append(out, GeneratedTag{ID: id, Status: "GENERATED", AccessCode: code})
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

// ListTags returns one page of tags, optionally filtered by batch.
func (s *Store) ListTags(ctx context.Context, batch *string, limit, offset int) ([]ListedTag, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, status::text, batch
		FROM tag
		WHERE ($1::text IS NULL OR batch = $1)
		ORDER BY created_at, id
		LIMIT $2 OFFSET $3
	`, batch, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ListedTag])
}

// ListGeneratedTags returns one page of tags that were never activated.
func (s *Store) ListGeneratedTags(ctx context.Context, batch *string, limit, offset int) ([]ListedTag, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, status::text, batch
		FROM tag
		WHERE status = 'GENERATED'
		  AND ($1::text IS NULL OR batch = $1)
		ORDER BY created_at, id
		LIMIT $2 OFFSET $3
	`, batch, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ListedTag])
}

// TagStatus returns the tag status. found is false when the id does not exist.
func (s *Store) TagStatus(ctx context.Context, id string) (status string, found bool, err error) {
	err = s.pool.QueryRow(ctx, `SELECT status::text FROM tag WHERE id = $1`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return status, true, nil
}

// ActivatedTag loads a tag only when its status is ACTIVATED.
func (s *Store) ActivatedTag(ctx context.Context, id string) (ActivatedTag, bool, error) {
	var tag ActivatedTag
	err := s.pool.QueryRow(ctx, `
		SELECT t.id, c.slug, c.name, c.fields_schema, t.profile_data
		FROM tag t
		JOIN category c ON c.id = t.category_id
		WHERE t.id = $1 AND t.status = 'ACTIVATED'
	`, id).Scan(&tag.ID, &tag.Slug, &tag.Name, &tag.FieldsSchema, &tag.ProfileData)
	if errors.Is(err, pgx.ErrNoRows) {
		return ActivatedTag{}, false, nil
	}
	if err != nil {
		return ActivatedTag{}, false, err
	}
	return tag, true, nil
}

// ListActiveCategories returns categories with active = true, ordered by name.
func (s *Store) ListActiveCategories(ctx context.Context) ([]Category, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, slug, name, fields_schema
		FROM category
		WHERE active
		ORDER BY name
	`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Category])
}
