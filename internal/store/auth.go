package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrEmailTaken means register hit a unique email.
var ErrEmailTaken = errors.New("email_taken")

// ErrNotFound means the row was missing.
var ErrNotFound = errors.New("not_found")

// ErrConflict means the row state rejected the mutation.
var ErrConflict = errors.New("conflict")

// User is an authenticated account row.
type User struct {
	ID              string
	Name            string
	Email           string
	Phone           *string
	PasswordHash    string
	EmailVerifiedAt *time.Time
	ConsentAt       *time.Time
	CreatedAt       time.Time
}

// CreateUser inserts a new account. consentAt may be nil.
func (s *Store) CreateUser(ctx context.Context, name, email string, phone *string, passwordHash string, consentAt *time.Time) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		INSERT INTO "user" (name, email, phone, password_hash, consent_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text, name, email, phone, password_hash, email_verified_at, consent_at, created_at
	`, name, email, phone, passwordHash, consentAt).Scan(
		&u.ID, &u.Name, &u.Email, &u.Phone, &u.PasswordHash, &u.EmailVerifiedAt, &u.ConsentAt, &u.CreatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return User{}, ErrEmailTaken
		}
		return User{}, err
	}
	return u, nil
}

// UpdateUnverifiedUser refreshes profile fields for an account that has not verified email yet.
func (s *Store) UpdateUnverifiedUser(ctx context.Context, userID, name string, phone *string, passwordHash string, consentAt *time.Time) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		UPDATE "user"
		SET name = $2, phone = $3, password_hash = $4, consent_at = COALESCE($5, consent_at)
		WHERE id = $1::uuid AND email_verified_at IS NULL
		RETURNING id::text, name, email, phone, password_hash, email_verified_at, consent_at, created_at
	`, userID, name, phone, passwordHash, consentAt).Scan(
		&u.ID, &u.Name, &u.Email, &u.Phone, &u.PasswordHash, &u.EmailVerifiedAt, &u.ConsentAt, &u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrConflict
	}
	if err != nil {
		return User{}, err
	}
	return u, nil
}

// UserByEmail loads a user by email.
func (s *Store) UserByEmail(ctx context.Context, email string) (User, bool, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, name, email, phone, password_hash, email_verified_at, consent_at, created_at
		FROM "user" WHERE email = $1
	`, email).Scan(
		&u.ID, &u.Name, &u.Email, &u.Phone, &u.PasswordHash, &u.EmailVerifiedAt, &u.ConsentAt, &u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, err
	}
	return u, true, nil
}

// UserByID loads a user by id.
func (s *Store) UserByID(ctx context.Context, id string) (User, bool, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, name, email, phone, password_hash, email_verified_at, consent_at, created_at
		FROM "user" WHERE id = $1::uuid
	`, id).Scan(
		&u.ID, &u.Name, &u.Email, &u.Phone, &u.PasswordHash, &u.EmailVerifiedAt, &u.ConsentAt, &u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, err
	}
	return u, true, nil
}

// CreateEmailChallenge stores a hashed one-time code. Older open codes for the same purpose are consumed.
// Returns the new challenge id so callers can invalidate it if delivery fails.
func (s *Store) CreateEmailChallenge(ctx context.Context, userID, purpose, codeHash string, expiresAt time.Time) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		UPDATE email_challenge
		SET consumed_at = now()
		WHERE user_id = $1::uuid AND purpose = $2 AND consumed_at IS NULL
	`, userID, purpose); err != nil {
		return "", err
	}
	var id string
	if err := tx.QueryRow(ctx, `
		INSERT INTO email_challenge (user_id, purpose, code_hash, expires_at)
		VALUES ($1::uuid, $2, $3, $4)
		RETURNING id::text
	`, userID, purpose, codeHash, expiresAt).Scan(&id); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return id, nil
}

// InvalidateEmailChallenge marks a challenge as consumed (e.g. mail delivery failed after insert).
func (s *Store) InvalidateEmailChallenge(ctx context.Context, challengeID string, now time.Time) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE email_challenge
		SET consumed_at = $2
		WHERE id = $1::uuid AND consumed_at IS NULL
	`, challengeID, now)
	return err
}

// ConsumeEmailChallenge marks a valid open challenge as used.
func (s *Store) ConsumeEmailChallenge(ctx context.Context, userID, purpose, code string, check func(hash, secret string) bool, now time.Time) error {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, code_hash, expires_at
		FROM email_challenge
		WHERE user_id = $1::uuid AND purpose = $2 AND consumed_at IS NULL
		ORDER BY created_at DESC
		LIMIT 5
	`, userID, purpose)
	if err != nil {
		return err
	}
	defer rows.Close()

	type row struct {
		id        string
		hash      string
		expiresAt time.Time
	}
	var candidates []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.hash, &r.expiresAt); err != nil {
			return err
		}
		candidates = append(candidates, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, c := range candidates {
		if now.After(c.expiresAt) {
			continue
		}
		if !check(c.hash, code) {
			continue
		}
		tag, err := s.pool.Exec(ctx, `
			UPDATE email_challenge
			SET consumed_at = $2
			WHERE id = $1::uuid AND consumed_at IS NULL
		`, c.id, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			return nil
		}
	}
	return ErrNotFound
}

// MarkEmailVerified sets email_verified_at when still null.
func (s *Store) MarkEmailVerified(ctx context.Context, userID string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE "user" SET email_verified_at = $2
		WHERE id = $1::uuid AND email_verified_at IS NULL
	`, userID, at)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		// Already verified is fine for verify-email idempotency after consume.
		return nil
	}
	return nil
}

// UpdatePasswordHash replaces the password hash.
func (s *Store) UpdatePasswordHash(ctx context.Context, userID, passwordHash string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE "user" SET password_hash = $2 WHERE id = $1::uuid
	`, userID, passwordHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}
