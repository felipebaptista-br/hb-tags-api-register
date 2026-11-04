package config

import "testing"

func setAuthEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://localhost/hbtags")
	t.Setenv("ADMIN_API_KEY", "secret")
	t.Setenv("APP_URL", "https://app.example/")
	t.Setenv("FRONTEND_ORIGIN", "https://front.example")
	t.Setenv("PORT", "8080")
	t.Setenv("JWT_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("EMAILJS_SERVICE_ID", "service_test")
	t.Setenv("EMAILJS_TEMPLATE_ID", "template_test")
	t.Setenv("EMAILJS_PUBLIC_KEY", "public_test")
	t.Setenv("EMAILJS_PRIVATE_KEY", "private_test")
}

func TestLoad(t *testing.T) {
	setAuthEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AppURL != "https://app.example" {
		t.Fatalf("APP_URL = %s", cfg.AppURL)
	}
	if cfg.Port != "8080" {
		t.Fatalf("PORT = %s", cfg.Port)
	}
}

func TestLoadRejectsMissingAndInvalidValues(t *testing.T) {
	setAuthEnv(t)
	t.Setenv("FRONTEND_ORIGIN", "https://front.example/app")
	if _, err := Load(); err == nil {
		t.Fatal("expected origin with a path to be rejected")
	}

	t.Setenv("FRONTEND_ORIGIN", "https://front.example")
	t.Setenv("PORT", "0")
	if _, err := Load(); err == nil {
		t.Fatal("expected port 0 to be rejected")
	}

	t.Setenv("PORT", "8080")
	t.Setenv("ADMIN_API_KEY", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected a missing API key to be rejected")
	}

	t.Setenv("ADMIN_API_KEY", "secret")
	t.Setenv("JWT_SECRET", "short")
	if _, err := Load(); err == nil {
		t.Fatal("expected short JWT_SECRET to be rejected")
	}
}
