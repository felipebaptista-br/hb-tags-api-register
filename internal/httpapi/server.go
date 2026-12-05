package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/felipebaptista-br/hb-tags-api-register/internal/auth"
	"github.com/felipebaptista-br/hb-tags-api-register/internal/config"
	"github.com/felipebaptista-br/hb-tags-api-register/internal/ids"
	"github.com/felipebaptista-br/hb-tags-api-register/internal/mailer"
	"github.com/felipebaptista-br/hb-tags-api-register/internal/store"
	"golang.org/x/time/rate"
)

type api struct {
	cfg            config.Config
	store          *store.Store
	mailer         mailer.Mailer
	logger         *slog.Logger
	limiter        *ipLimiter
	requestTimeout time.Duration
}

// New builds the HTTP handler with recovery, request id, access log, timeout, and IP rate limit.
func New(cfg config.Config, st *store.Store, m mailer.Mailer, logger *slog.Logger, limit rate.Limit, burst int, requestTimeout time.Duration) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	if m == nil {
		m = &mailer.Stub{}
	}
	if burst < 1 {
		burst = 1
	}
	if requestTimeout <= 0 {
		requestTimeout = 10 * time.Second
	}
	a := &api{
		cfg:    cfg,
		store:  st,
		mailer: m,
		logger: logger,
		limiter: &ipLimiter{
			limit: limit,
			burst: burst,
			ips:   map[string]*rate.Limiter{},
		},
		requestTimeout: requestTimeout,
	}
	return a.middleware(a.routes())
}

func (a *api) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/admin/tags/access-codes", a.adminAccessCodes)
	mux.HandleFunc("/api/admin/tags/qrs", a.adminTagQRs)
	mux.HandleFunc("/api/admin/tags/{id}/reset", a.adminTagReset)
	mux.HandleFunc("/api/admin/tags", a.adminTags)

	mux.HandleFunc("/api/auth/register", a.withCORSWrite(a.register))
	mux.HandleFunc("/api/auth/verify-email/resend", a.withCORSWrite(a.verifyEmailResend))
	mux.HandleFunc("/api/auth/verify-email", a.withCORSWrite(a.verifyEmail))
	mux.HandleFunc("/api/auth/login", a.withCORSWrite(a.login))
	mux.HandleFunc("/api/auth/password/forgot", a.withCORSWrite(a.passwordForgot))
	mux.HandleFunc("/api/auth/password/reset", a.withCORSWrite(a.passwordReset))
	mux.HandleFunc("/api/auth/password/change-request", a.withCORSWrite(a.passwordChangeRequest))
	mux.HandleFunc("/api/auth/password/change", a.withCORSWrite(a.passwordChange))

	mux.HandleFunc("/api/me/tags/{id}/activate", a.withCORSWrite(a.meTagActivate))
	mux.HandleFunc("/api/me/tags/{id}/suspend", a.withCORSWrite(a.meTagSuspend))
	mux.HandleFunc("/api/me/tags/{id}", a.withCORSWrite(a.meTag))
	mux.HandleFunc("/api/me/tags", a.withCORSWrite(a.meTags))

	mux.HandleFunc("/api/tags/{id}/resolve", a.withCORS(a.resolve))
	mux.HandleFunc("/api/public/tags/{id}", a.withCORS(a.publicTag))
	mux.HandleFunc("/api/categories", a.withCORS(a.categories))
	mux.HandleFunc("/healthz", a.healthz)
	return routeHandler{mux: mux}
}

type routeHandler struct {
	mux *http.ServeMux
}

func (h routeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, pattern := h.mux.Handler(r)
	if pattern == "" {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	h.mux.ServeHTTP(w, r)
}

func (a *api) withCORS(next http.HandlerFunc) http.HandlerFunc {
	return a.cors(next, "GET, OPTIONS")
}

func (a *api) withCORSWrite(next http.HandlerFunc) http.HandlerFunc {
	return a.cors(next, "GET, POST, PATCH, OPTIONS")
}

func (a *api) cors(next http.HandlerFunc, methods string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Vary", "Origin")
		if r.Header.Get("Origin") == a.cfg.FrontendOrigin {
			w.Header().Set("Access-Control-Allow-Origin", a.cfg.FrontendOrigin)
			w.Header().Set("Access-Control-Allow-Methods", methods)
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Request-ID, Authorization")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next(w, r)
	}
}

func (a *api) tagURL(id string) string {
	return a.cfg.AppURL + "/" + id
}

func newAccessCode() (string, error) {
	return auth.GenerateAccessCode(ids.Alphabet)
}
