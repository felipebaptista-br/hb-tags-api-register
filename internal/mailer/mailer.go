package mailer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Mailer sends transactional email.
type Mailer interface {
	SendCode(ctx context.Context, to, purpose, code string) error
}

// Stub records messages for tests.
type Stub struct {
	mu       sync.Mutex
	Messages []Message
	FailErr  error // if set, next SendCode returns this error once
}

// Message is a captured stub email.
type Message struct {
	To      string
	Purpose string
	Code    string
}

// SendCode appends the message.
func (s *Stub) SendCode(_ context.Context, to, purpose, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.FailErr != nil {
		err := s.FailErr
		s.FailErr = nil
		return err
	}
	s.Messages = append(s.Messages, Message{To: to, Purpose: purpose, Code: code})
	return nil
}

// Last returns the most recent message, if any.
func (s *Stub) Last() (Message, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.Messages) == 0 {
		return Message{}, false
	}
	return s.Messages[len(s.Messages)-1], true
}

// Log writes codes to the process logger (local / incomplete EmailJS config).
type Log struct {
	Logger *slog.Logger
}

// SendCode logs the outbound code instead of calling an email provider.
func (l *Log) SendCode(_ context.Context, to, purpose, code string) error {
	logger := l.Logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.Info("email_code", "to", to, "purpose", purpose, "code", code)
	return nil
}

// UseEmailJS reports whether EmailJS credentials are complete.
func UseEmailJS(serviceID, templateID, publicKey, privateKey string) bool {
	return strings.TrimSpace(serviceID) != "" &&
		strings.TrimSpace(templateID) != "" &&
		strings.TrimSpace(publicKey) != "" &&
		strings.TrimSpace(privateKey) != ""
}

// EmailJS sends mail through the EmailJS REST API (server-side).
type EmailJS struct {
	ServiceID  string
	TemplateID string
	PublicKey  string
	PrivateKey string
	Client     *http.Client
}

type emailJSPayload struct {
	ServiceID      string         `json:"service_id"`
	TemplateID     string         `json:"template_id"`
	UserID         string         `json:"user_id"`
	AccessToken    string         `json:"accessToken"`
	TemplateParams map[string]any `json:"template_params"`
}

// SendCode posts a verification or password-change code via EmailJS.
func (e *EmailJS) SendCode(ctx context.Context, to, purpose, code string) error {
	if !UseEmailJS(e.ServiceID, e.TemplateID, e.PublicKey, e.PrivateKey) {
		return fmt.Errorf("emailjs not configured")
	}
	client := e.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	body, err := json.Marshal(emailJSPayload{
		ServiceID:   e.ServiceID,
		TemplateID:  e.TemplateID,
		UserID:      e.PublicKey,
		AccessToken: e.PrivateKey,
		TemplateParams: map[string]any{
			"name":    "HB Tags",
			"email":   to,
			"subject": codeSubject(purpose),
			"code":    code,
			"message": codeMessage(purpose, code),
		},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.emailjs.com/api/v1.0/email/send", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
	if res.StatusCode >= 300 {
		msg := strings.TrimSpace(string(respBody))
		if msg == "" {
			msg = res.Status
		}
		return fmt.Errorf("emailjs status %d: %s", res.StatusCode, msg)
	}
	return nil
}

func codeSubject(purpose string) string {
	switch purpose {
	case "password_change", "password_reset":
		return "Altere sua senha"
	default:
		return "Confirme seu e-mail"
	}
}

func codeMessage(purpose, code string) string {
	switch purpose {
	case "password_change", "password_reset":
		return "Seu código para alterar a senha é: " + code + ". Ele expira em 15 minutos."
	default:
		return "Seu código de confirmação é: " + code + ". Ele expira em 15 minutos."
	}
}
