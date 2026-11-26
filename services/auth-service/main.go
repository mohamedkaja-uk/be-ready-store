package main

import (
"context"
"database/sql"
"encoding/json"
"errors"
"log"
"net/http"
"os"
"strings"
"time"

"github.com/golang-jwt/jwt/v5"
_ "github.com/lib/pq"
"golang.org/x/crypto/bcrypt"
)

type contextKey string

const userIDKey contextKey = "userID"

type RegisterRequest struct {
FullName string `json:"full_name"`
Email    string `json:"email"`
Password string `json:"password"`
Postcode string `json:"postcode"`
}

type LoginRequest struct {
Email    string `json:"email"`
Password string `json:"password"`
}

type UserProfile struct {
ID       string `json:"id"`
FullName string `json:"full_name"`
Email    string `json:"email"`
Postcode string `json:"postcode"`
}

type AuthResponse struct {
Token string      `json:"token"`
User  UserProfile `json:"user"`
}

var (
db             *sql.DB
jwtSecret      []byte
allowedOrigins map[string]bool
)

func main() {
dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
secret := os.Getenv("JWT_SECRET")
if dbURL == "" || len(secret) < 32 {
log.Fatal("DATABASE_URL and a strong JWT_SECRET (32+ chars) are required")
}
jwtSecret = []byte(secret)

allowedOrigins = parseAllowedOrigins(os.Getenv("ALLOWED_ORIGINS"))

var err error
db, err = sql.Open("postgres", dbURL)
if err != nil {
log.Fatal(err)
}
defer db.Close()

db.SetMaxOpenConns(10)
db.SetMaxIdleConns(5)
db.SetConnMaxLifetime(30 * time.Minute)
resetStore := NewPGPasswordResetStore(db)
resetSender := LogResetTokenSender{}

if err := db.Ping(); err != nil {
log.Fatalf("database ping failed: %v", err)
}

mux := http.NewServeMux()
mux.HandleFunc("POST /api/v1/auth/register", handleRegister)
mux.HandleFunc("POST /api/v1/auth/login", handleLogin)
mux.HandleFunc("POST /api/v1/auth/forgot-password", ForgotPasswordHandler(resetStore, resetSender, time.Now))
mux.HandleFunc("POST /api/v1/auth/reset-password", ResetPasswordHandler(resetStore, time.Now))
mux.Handle("GET /api/v1/auth/me", requireAuth(http.HandlerFunc(handleMe)))
mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
w.WriteHeader(http.StatusOK)
_, _ = w.Write([]byte("ok"))
})

port := os.Getenv("PORT")
if port == "" {
port = "8081"
}

srv := &http.Server{
Addr:              ":" + port,
Handler:           withSecurityHeaders(withCORS(mux)),
ReadHeaderTimeout: 5 * time.Second,
ReadTimeout:       10 * time.Second,
WriteTimeout:      10 * time.Second,
}

log.Printf("auth-service listening on :%s", port)
log.Fatal(srv.ListenAndServe())
}

func parseAllowedOrigins(raw string) map[string]bool {
out := map[string]bool{
"https://rare-goods.uk":     true,
"https://www.rare-goods.uk": true,
}
for _, origin := range strings.Split(raw, ",") {
o := strings.TrimSpace(origin)
if o != "" {
out[o] = true
}
}
return out
}

func handleRegister(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request body", http.StatusBadRequest)
		return
	}

	req.FullName = strings.TrimSpace(req.FullName)
	req.Postcode = strings.ToUpper(strings.TrimSpace(req.Postcode))

	email, err := NormalizeAndValidateEmail(req.Email)
	if err != nil {
		writeJSONError(w, "please enter a valid email address", http.StatusBadRequest)
		return
	}
	req.Email = email

	if req.FullName == "" || len(req.Password) < 8 {
		writeJSONError(w, "name and password (8+ chars) are required", http.StatusBadRequest)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		writeJSONError(w, "failed to process password", http.StatusInternalServerError)
		return
	}

	var userID string
	err = db.QueryRowContext(
		r.Context(),
		`INSERT INTO users (full_name, email, password_hash, postcode)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id`,
		req.FullName, req.Email, string(hash), req.Postcode,
	).Scan(&userID)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "23505") {
			writeJSONError(w, "an account with this email already exists", http.StatusConflict)
			return
		}
		log.Printf("register db error: %v", err)
		writeJSONError(w, "could not create account", http.StatusInternalServerError)
		return
	}

	token, err := signJWT(userID, req.Email)
	if err != nil {
		writeJSONError(w, "failed to issue session token", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, AuthResponse{
		Token: token,
		User: UserProfile{
			ID:       userID,
			FullName: req.FullName,
			Email:    req.Email,
			Postcode: req.Postcode,
		},
	})
}

func handleLogin(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request body", http.StatusBadRequest)
		return
	}

	email, err := NormalizeAndValidateEmail(req.Email)
	if err != nil || req.Password == "" {
		writeJSONError(w, "invalid email or password", http.StatusUnauthorized)
		return
	}

	var user UserProfile
	var hash string
	err = db.QueryRowContext(
		r.Context(),
		`SELECT id, full_name, email, COALESCE(postcode, ''), password_hash
		 FROM users WHERE email = $1`,
		email,
	).Scan(&user.ID, &user.FullName, &user.Email, &user.Postcode, &hash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		writeJSONError(w, "invalid email or password", http.StatusUnauthorized)
		return
	}

	token, err := signJWT(user.ID, user.Email)
	if err != nil {
		writeJSONError(w, "failed to issue session token", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, AuthResponse{
		Token: token,
		User:  user,
	})
}

func handleMe(w http.ResponseWriter, r *http.Request) {
userID, ok := r.Context().Value(userIDKey).(string)
if !ok || userID == "" {
writeJSONError(w, "unauthorized", http.StatusUnauthorized)
return
}

var user UserProfile
err := db.QueryRowContext(
r.Context(),
`SELECT id, full_name, email, COALESCE(postcode, '') FROM users WHERE id = $1`,
userID,
).Scan(&user.ID, &user.FullName, &user.Email, &user.Postcode)
if err != nil {
writeJSONError(w, "user not found", http.StatusNotFound)
return
}

writeJSON(w, http.StatusOK, user)
}

func requireAuth(next http.Handler) http.Handler {
return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
authHeader := r.Header.Get("Authorization")
if !strings.HasPrefix(authHeader, "Bearer ") {
writeJSONError(w, "missing or invalid authorization header", http.StatusUnauthorized)
return
}
rawToken := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))

userID, err := verifyJWT(rawToken)
if err != nil {
writeJSONError(w, "invalid or expired token", http.StatusUnauthorized)
return
}

ctx := context.WithValue(r.Context(), userIDKey, userID)
next.ServeHTTP(w, r.WithContext(ctx))
})
}

func signJWT(userID, email string) (string, error) {
now := time.Now()
claims := jwt.MapClaims{
"sub":   userID,
"email": email,
"iss":   "rare-goods.uk-auth",
"iat":   now.Unix(),
"exp":   now.Add(24 * time.Hour).Unix(),
}
token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
return token.SignedString(jwtSecret)
}

func verifyJWT(rawToken string) (string, error) {
token, err := jwt.Parse(rawToken, func(t *jwt.Token) (any, error) {
if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
return nil, errors.New("unexpected signing method")
}
return jwtSecret, nil
}, jwt.WithIssuer("rare-goods.uk-auth"), jwt.WithExpirationRequired())
if err != nil || !token.Valid {
return "", errors.New("invalid token")
}
sub, err := token.Claims.GetSubject()
if err != nil || sub == "" {
return "", errors.New("missing subject")
}
return sub, nil
}

func withCORS(next http.Handler) http.Handler {
return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
origin := r.Header.Get("Origin")
if allowedOrigins[origin] {
w.Header().Set("Access-Control-Allow-Origin", origin)
w.Header().Set("Vary", "Origin")
w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
}
if r.Method == http.MethodOptions {
w.WriteHeader(http.StatusNoContent)
return
}
next.ServeHTTP(w, r)
})
}

func withSecurityHeaders(next http.Handler) http.Handler {
return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
w.Header().Set("X-Content-Type-Options", "nosniff")
w.Header().Set("X-Frame-Options", "DENY")
w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
next.ServeHTTP(w, r)
})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
w.Header().Set("Content-Type", "application/json")
w.WriteHeader(status)
_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, message string, status int) {
writeJSON(w, status, map[string]string{"error": message})
}
