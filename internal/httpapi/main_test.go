package httpapi

import (
	"context"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/felipebaptista-br/hb-tags-api-register/internal/config"
	"github.com/felipebaptista-br/hb-tags-api-register/internal/mailer"
	"github.com/felipebaptista-br/hb-tags-api-register/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"
)

func TestMain(m *testing.M) {
	if os.Getenv("TEST_DATABASE_URL") != "" {
		if err := ensureSchema(); err != nil {
			log.Fatal(err)
		}
	}
	os.Exit(m.Run())
}

func ensureSchema() error {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return os.ErrNotExist
	}
	root := filepath.Join(filepath.Dir(file), "..", "..", "migrations")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := applyMigrationIfMissing(ctx, pool, filepath.Join(root, "000001_init.up.sql"), `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'tag'
		)`); err != nil {
		return err
	}
	if err := applyMigrationIfMissing(ctx, pool, filepath.Join(root, "000002_auth.up.sql"), `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'email_challenge'
		)`); err != nil {
		return err
	}
	return applyMigrationIfMissing(ctx, pool, filepath.Join(root, "000003_password_reset.up.sql"), `
		SELECT EXISTS (
			SELECT 1
			FROM pg_constraint
			WHERE conrelid = 'email_challenge'::regclass
			  AND contype = 'c'
			  AND pg_get_constraintdef(oid) LIKE '%password_reset%'
		)`)
}

func applyMigrationIfMissing(ctx context.Context, pool *pgxpool.Pool, path, existsSQL string) error {
	var exists bool
	if err := pool.QueryRow(ctx, existsSQL).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	_, err = conn.Conn().PgConn().Exec(ctx, string(body)).ReadAll()
	return err
}

func testMailer() *mailer.Stub {
	return &mailer.Stub{}
}

func testHandler(st *store.Store) http.Handler {
	return testHandlerMail(st, testMailer())
}

func testHandlerMail(st *store.Store, m mailer.Mailer) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{
		DatabaseURL:       "postgres://test",
		AdminAPIKey:       "test-admin-key",
		AppURL:            "https://app.example",
		FrontendOrigin:    "https://front.example",
		Port:              "8080",
		JWTSecret:         "0123456789abcdef0123456789abcdef",
		EmailJSServiceID:  "service_test",
		EmailJSTemplateID: "template_test",
		EmailJSPublicKey:  "public_test",
		EmailJSPrivateKey: "private_test",
	}
	return New(cfg, st, m, logger, rate.Inf, 1, 5*time.Second)
}

func openTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `TRUNCATE tag, category, email_challenge, "user"`); err != nil {
		t.Fatal(err)
	}
	return pool
}

func perform(handler http.Handler, method, target, body, apiKey string) *httptest.ResponseRecorder {
	return performAuth(handler, method, target, body, apiKey, "")
}

func performAuth(handler http.Handler, method, target, body, apiKey, bearer string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if apiKey != "" {
		req.Header.Set("x-api-key", apiKey)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}
