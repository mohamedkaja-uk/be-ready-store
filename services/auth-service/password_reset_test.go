package main_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	authservice "github.com/rare-goods-uk/auth-service"
	"golang.org/x/crypto/bcrypt"
)

type stubResetEntry struct {
	userID    string
	expiresAt time.Time
	used      bool
}

type stubPasswordResetStore struct {
	usersByEmail   map[string]string
	passwordHashes map[string]string
	tokensByHash   map[string]*stubResetEntry
}

func newStubResetStore() *stubPasswordResetStore {
	return &stubPasswordResetStore{
		usersByEmail:   map[string]string{"member@rare-goods.uk": "user-1"},
		passwordHashes: map[string]string{"user-1": "old-hash"},
		tokensByHash:   map[string]*stubResetEntry{},
	}
}

func (s *stubPasswordResetStore) FindUserIDByEmail(_ context.Context, normalizedEmail string) (string, error) {
	id, ok := s.usersByEmail[normalizedEmail]
	if !ok {
		return "", sql.ErrNoRows
	}
	return id, nil
}

func (s *stubPasswordResetStore) CreateResetToken(_ context.Context, userID, tokenHash string, expiresAt time.Time) error {
	s.tokensByHash[tokenHash] = &stubResetEntry{
		userID:    userID,
		expiresAt: expiresAt,
	}
	return nil
}

func (s *stubPasswordResetStore) ConsumeResetTokenAndUpdatePassword(
	_ context.Context,
	tokenHash string,
	newPasswordHash string,
	now time.Time,
) error {
	entry, ok := s.tokensByHash[tokenHash]
	if !ok || entry.used || !entry.expiresAt.After(now) {
		return authservice.ErrInvalidResetToken
	}
	entry.used = true
	s.passwordHashes[entry.userID] = newPasswordHash
	return nil
}

type captureResetSender struct {
	lastEmail string
	lastToken string
}

func (c *captureResetSender) SendPasswordReset(_ context.Context, email, rawToken string, _ time.Time) error {
	c.lastEmail = email
	c.lastToken = rawToken
	return nil
}

func TestForgotAndResetPasswordHandlers(t *testing.T) {
	store := newStubResetStore()
	sender := &captureResetSender{}
	now := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	forgotHandler := authservice.ForgotPasswordHandler(store, sender, clock)
	resetHandler := authservice.ResetPasswordHandler(store, clock)

	t.Run("forgot password returns 200 for unknown email without sending token", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"email": "unknown@rare-goods.uk"})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password", bytes.NewReader(body))
		rec := httptest.NewRecorder()
		forgotHandler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if sender.lastToken != "" {
			t.Fatalf("expected no token sent for unknown email, got %q", sender.lastToken)
		}
	})

	t.Run("forgot password issues single-use token and reset password updates hash", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"email": "  MEMBER@RARE-GOODS.UK "})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password", bytes.NewReader(body))
		rec := httptest.NewRecorder()
		forgotHandler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if sender.lastEmail != "member@rare-goods.uk" || sender.lastToken == "" {
			t.Fatalf("expected token sent to normalized email, got email=%q token=%q", sender.lastEmail, sender.lastToken)
		}

		// Advance 10 minutes (within 30m TTL) and reset password.
		now = now.Add(10 * time.Minute)
		resetBody, _ := json.Marshal(map[string]string{
			"token":        sender.lastToken,
			"new_password": "NewSecurePassword123!",
		})
		resetReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/reset-password", bytes.NewReader(resetBody))
		resetRec := httptest.NewRecorder()
		resetHandler.ServeHTTP(resetRec, resetReq)

		if resetRec.Code != http.StatusOK {
			t.Fatalf("expected 200 on valid reset, got %d (%s)", resetRec.Code, resetRec.Body.String())
		}
		if err := bcrypt.CompareHashAndPassword([]byte(store.passwordHashes["user-1"]), []byte("NewSecurePassword123!")); err != nil {
			t.Fatalf("expected password hash to be updated: %v", err)
		}

		// Reusing the same token must fail.
		replayReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/reset-password", bytes.NewReader(resetBody))
		replayRec := httptest.NewRecorder()
		resetHandler.ServeHTTP(replayRec, replayReq)

		if replayRec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 on reused token, got %d", replayRec.Code)
		}
	})
}