package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	resetTokenTTL         = 30 * time.Minute
	minResetPasswordLen   = 8
	resetGenericSuccess   = "if an account with that email exists, password reset instructions have been sent"
)

var (
	ErrInvalidResetToken = errors.New("invalid or expired password reset token")
)

type ForgotPasswordRequest struct {
	Email string `json:"email"`
}

type ResetPasswordRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

// PasswordResetStore abstracts persistence for password reset tokens and password updates.
type PasswordResetStore interface {
	FindUserIDByEmail(ctx context.Context, normalizedEmail string) (string, error)
	CreateResetToken(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error
	ConsumeResetTokenAndUpdatePassword(ctx context.Context, tokenHash, newPasswordHash string, now time.Time) error
}

// ResetTokenSender delivers the raw reset token/link to the user.
type ResetTokenSender interface {
	SendPasswordReset(ctx context.Context, email, rawToken string, expiresAt time.Time) error
}

// LogResetTokenSender is a safe default sender that logs metadata without exposing raw tokens in production logs.
type LogResetTokenSender struct{}

func (LogResetTokenSender) SendPasswordReset(_ context.Context, email string, _ string, expiresAt time.Time) error {
	log.Printf("password reset requested for %s (expires at %s)", email, expiresAt.UTC().Format(time.RFC3339))
	return nil
}

type PGPasswordResetStore struct {
	db *sql.DB
}

func NewPGPasswordResetStore(db *sql.DB) *PGPasswordResetStore {
	return &PGPasswordResetStore{db: db}
}

func (s *PGPasswordResetStore) FindUserIDByEmail(ctx context.Context, normalizedEmail string) (string, error) {
	var userID string
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE email = $1`,
		normalizedEmail,
	).Scan(&userID)
	if err != nil {
		return "", err
	}
	return userID, nil
}

func (s *PGPasswordResetStore) CreateResetToken(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO password_reset_tokens (user_id, token_hash, expires_at)
		 VALUES ($1, $2, $3)`,
		userID, tokenHash, expiresAt,
	)
	return err
}

func (s *PGPasswordResetStore) ConsumeResetTokenAndUpdatePassword(
	ctx context.Context,
	tokenHash string,
	newPasswordHash string,
	now time.Time,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var tokenID, userID string
	err = tx.QueryRowContext(
		ctx,
		`SELECT id, user_id
		 FROM password_reset_tokens
		 WHERE token_hash = $1
		   AND used_at IS NULL
		   AND expires_at > $2
		 FOR UPDATE`,
		tokenHash, now,
	).Scan(&tokenID, &userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidResetToken
		}
		return err
	}

	res, err := tx.ExecContext(
		ctx,
		`UPDATE password_reset_tokens
		 SET used_at = $1
		 WHERE id = $2 AND used_at IS NULL`,
		now, tokenID,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil || affected != 1 {
		return ErrInvalidResetToken
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE users SET password_hash = $1 WHERE id = $2`,
		newPasswordHash, userID,
	); err != nil {
		return err
	}

	return tx.Commit()
}

// GenerateResetToken returns a high-entropy raw token and its SHA-256 hex hash.
func GenerateResetToken() (rawToken string, tokenHash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	rawToken = hex.EncodeToString(buf)
	tokenHash = HashResetToken(rawToken)
	return rawToken, tokenHash, nil
}

// HashResetToken returns the SHA-256 hex digest of a raw reset token.
func HashResetToken(rawToken string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(rawToken)))
	return hex.EncodeToString(sum[:])
}

func ForgotPasswordHandler(store PasswordResetStore, sender ResetTokenSender, nowFn func() time.Time) http.HandlerFunc {
	if nowFn == nil {
		nowFn = time.Now
	}
	if sender == nil {
		sender = LogResetTokenSender{}
	}

	return func(w http.ResponseWriter, r *http.Request) {
		var req ForgotPasswordRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSONError(w, "invalid request body", http.StatusBadRequest)
			return
		}

		email, err := NormalizeAndValidateEmail(req.Email)
		if err != nil {
			// Return the same neutral response or 400; returning 200 avoids leaking email existence.
			writeJSON(w, http.StatusOK, map[string]string{"message": resetGenericSuccess})
			return
		}

		userID, err := store.FindUserIDByEmail(r.Context(), email)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeJSON(w, http.StatusOK, map[string]string{"message": resetGenericSuccess})
				return
			}
			log.Printf("forgot-password lookup error: %v", err)
			writeJSONError(w, "could not process request", http.StatusInternalServerError)
			return
		}

		rawToken, tokenHash, err := GenerateResetToken()
		if err != nil {
			log.Printf("reset token generation error: %v", err)
			writeJSONError(w, "could not process request", http.StatusInternalServerError)
			return
		}

		expiresAt := nowFn().UTC().Add(resetTokenTTL)
		if err := store.CreateResetToken(r.Context(), userID, tokenHash, expiresAt); err != nil {
			log.Printf("create reset token error: %v", err)
			writeJSONError(w, "could not process request", http.StatusInternalServerError)
			return
		}

		if err := sender.SendPasswordReset(r.Context(), email, rawToken, expiresAt); err != nil {
			log.Printf("send reset token error: %v", err)
			writeJSONError(w, "could not send reset instructions", http.StatusInternalServerError)
			return
		}

		writeJSON(w, http.StatusOK, map[string]string{"message": resetGenericSuccess})
	}
}

func ResetPasswordHandler(store PasswordResetStore, nowFn func() time.Time) http.HandlerFunc {
	if nowFn == nil {
		nowFn = time.Now
	}

	return func(w http.ResponseWriter, r *http.Request) {
		var req ResetPasswordRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSONError(w, "invalid request body", http.StatusBadRequest)
			return
		}

		rawToken := strings.TrimSpace(req.Token)
		if rawToken == "" || len(req.NewPassword) < minResetPasswordLen {
			writeJSONError(w, "valid token and password (8+ chars) are required", http.StatusBadRequest)
			return
		}

		hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), 12)
		if err != nil {
			writeJSONError(w, "failed to process password", http.StatusInternalServerError)
			return
		}

		tokenHash := HashResetToken(rawToken)
		err = store.ConsumeResetTokenAndUpdatePassword(r.Context(), tokenHash, string(hash), nowFn().UTC())
		if err != nil {
			if errors.Is(err, ErrInvalidResetToken) {
				writeJSONError(w, "invalid or expired reset token", http.StatusBadRequest)
				return
			}
			log.Printf("reset password error: %v", err)
			writeJSONError(w, "could not reset password", http.StatusInternalServerError)
			return
		}

		writeJSON(w, http.StatusOK, map[string]string{"message": "password has been reset"})
	}
}