package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const orderAuthIssuer = "rare-goods.uk-auth"

type OrderRecord struct {
	ID        string    `json:"id"`
	UserID    string    `json:"-"`
	Status    string    `json:"status"`
	TotalGBP  float64   `json:"total_gbp"`
	Currency  string    `json:"currency"`
	Summary   string    `json:"summary"`
	CreatedAt time.Time `json:"created_at"`
}

// OrderStore abstracts order persistence so unit tests can mock the store.
type OrderStore interface {
	ListOrdersByUser(ctx context.Context, userID string) ([]OrderRecord, error)
}

type PGOrderStore struct {
	pool *pgxpool.Pool
}

func NewPGOrderStore(pool *pgxpool.Pool) *PGOrderStore {
	return &PGOrderStore{pool: pool}
}

func (s *PGOrderStore) ListOrdersByUser(ctx context.Context, userID string) ([]OrderRecord, error) {
	if s.pool == nil {
		return nil, errors.New("database pool is not initialized")
	}

	rows, err := s.pool.Query(
		ctx,
		`SELECT id, user_id, status, total_gbp, currency, summary, created_at
		 FROM orders
		 WHERE user_id = $1
		 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := make([]OrderRecord, 0)
	for rows.Next() {
		var o OrderRecord
		if err := rows.Scan(&o.ID, &o.UserID, &o.Status, &o.TotalGBP, &o.Currency, &o.Summary, &o.CreatedAt); err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return orders, nil
}

// ExtractBearerUserID validates a Bearer JWT signed with secret and returns the subject user ID.
func ExtractBearerUserID(authHeader string, secret []byte) (string, error) {
	if len(secret) == 0 {
		return "", errors.New("missing jwt secret")
	}
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return "", errors.New("missing bearer token")
	}
	rawToken := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	if rawToken == "" {
		return "", errors.New("empty bearer token")
	}

	token, err := jwt.Parse(rawToken, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return secret, nil
	}, jwt.WithIssuer(orderAuthIssuer), jwt.WithExpirationRequired())
	if err != nil || !token.Valid {
		return "", errors.New("invalid or expired token")
	}

	sub, err := token.Claims.GetSubject()
	if err != nil || strings.TrimSpace(sub) == "" {
		return "", errors.New("missing token subject")
	}
	return sub, nil
}

// OrdersHandler serves authenticated, user-scoped member order history.
func OrdersHandler(store OrderStore, secret []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := ExtractBearerUserID(r.Header.Get("Authorization"), secret)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
			return
		}

		orders, err := store.ListOrdersByUser(r.Context(), userID)
		if err != nil {
			log.Printf("list orders error for user %s: %v", userID, err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to load orders"})
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"orders": orders,
		})
	}
}