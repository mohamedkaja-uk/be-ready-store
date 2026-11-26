package main_test

import (
"context"
"encoding/json"
"net/http"
"net/http/httptest"
"testing"
"time"

storefront "be-ready-store"
"github.com/golang-jwt/jwt/v5"
)

type stubOrderStore struct {
lastUserID string
byUser     map[string][]storefront.OrderRecord
}

func (s *stubOrderStore) ListOrdersByUser(_ context.Context, userID string) ([]storefront.OrderRecord, error) {
s.lastUserID = userID
return s.byUser[userID], nil
}

func makeTestJWT(t *testing.T, secret []byte, sub string, exp time.Time) string {
t.Helper()
claims := jwt.MapClaims{
"sub": sub,
"iss": "rare-goods.uk-auth",
"iat": time.Now().Add(-1 * time.Minute).Unix(),
"exp": exp.Unix(),
}
token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
if err != nil {
t.Fatalf("failed to sign test jwt: %v", err)
}
return token
}

func TestOrdersHandler(t *testing.T) {
secret := []byte("super-secret-test-key-that-is-32-chars-long")
store := &stubOrderStore{
byUser: map[string][]storefront.OrderRecord{
"user-123": {
{
ID:        "ord-1",
UserID:    "user-123",
Status:    "paid",
TotalGBP:  48.00,
Currency:  "GBP",
Summary:   "Kyoto Ceremonial Matcha x2",
CreatedAt: time.Now().UTC(),
},
},
"user-999": {
{
ID:        "ord-other",
UserID:    "user-999",
Status:    "paid",
TotalGBP:  99.00,
Currency:  "GBP",
Summary:   "Other User Order",
CreatedAt: time.Now().UTC(),
},
},
},
}

handler := storefront.OrdersHandler(store, secret)

t.Run("rejects missing bearer token", func(t *testing.T) {
req := httptest.NewRequest(http.MethodGet, "/api/v1/orders", nil)
rec := httptest.NewRecorder()
handler.ServeHTTP(rec, req)

if rec.Code != http.StatusUnauthorized {
t.Fatalf("expected 401, got %d", rec.Code)
}
})

t.Run("rejects expired token", func(t *testing.T) {
expired := makeTestJWT(t, secret, "user-123", time.Now().Add(-1*time.Hour))
req := httptest.NewRequest(http.MethodGet, "/api/v1/orders", nil)
req.Header.Set("Authorization", "Bearer "+expired)
rec := httptest.NewRecorder()
handler.ServeHTTP(rec, req)

if rec.Code != http.StatusUnauthorized {
t.Fatalf("expected 401 for expired token, got %d", rec.Code)
}
})

t.Run("returns only orders belonging to authenticated user", func(t *testing.T) {
valid := makeTestJWT(t, secret, "user-123", time.Now().Add(1*time.Hour))
req := httptest.NewRequest(http.MethodGet, "/api/v1/orders?user_id=user-999", nil)
req.Header.Set("Authorization", "Bearer "+valid)
rec := httptest.NewRecorder()
handler.ServeHTTP(rec, req)

if rec.Code != http.StatusOK {
t.Fatalf("expected 200, got %d", rec.Code)
}
if store.lastUserID != "user-123" {
t.Fatalf("expected store queried with token subject user-123, got %q", store.lastUserID)
}

var body struct {
Orders []storefront.OrderRecord `json:"orders"`
}
if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
t.Fatalf("failed to decode response: %v", err)
}
if len(body.Orders) != 1 || body.Orders[0].ID != "ord-1" {
t.Fatalf("unexpected orders payload: %+v", body.Orders)
}
})
}
