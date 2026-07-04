package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	sndb "github.com/porchezhian/streamnest/server/internal/db"
)

var jwtSecret []byte

// SetSecret initializes the package-level JWT secret. Must be called before generating/parsing tokens.
func SetSecret(secret string) {
	jwtSecret = []byte(secret)
}

type contextKey string

const userIDKey contextKey = "userID"

type Claims struct {
	UserID       int64  `json:"uid"`
	DeviceID     string `json:"did"`
	DeviceStatus string `json:"dstatus"`
	jwt.RegisteredClaims
}

func GenerateToken(userID int64, deviceID, deviceStatus string) (string, error) {
	claims := Claims{
		UserID:       userID,
		DeviceID:     deviceID,
		DeviceStatus: deviceStatus,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(jwtSecret)
}

func ParseToken(tokenStr string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
		return jwtSecret, nil
	})
	if err != nil || !token.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

// Middleware validates the Authorization: Bearer <token> header or the token query parameter,
// checks the device status in the database, and injects the user ID into the request context.
func Middleware(database *sql.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var tokenStr string
			authHeader := r.Header.Get("Authorization")
			if strings.HasPrefix(authHeader, "Bearer ") {
				tokenStr = strings.TrimPrefix(authHeader, "Bearer ")
			} else if qToken := r.URL.Query().Get("token"); qToken != "" {
				tokenStr = qToken
			} else {
				http.Error(w, "missing or invalid Authorization header or token query parameter", http.StatusUnauthorized)
				return
			}

			claims, err := ParseToken(tokenStr)
			if err != nil {
				http.Error(w, "invalid or expired token", http.StatusUnauthorized)
				return
			}

			status, err := sndb.GetDeviceStatus(database, claims.DeviceID)
			if err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			if status == "revoked" {
				http.Error(w, "device access revoked", http.StatusForbidden)
				return
			}
			if status == "pending" {
				http.Error(w, "device pending approval", http.StatusForbidden)
				return
			}

			ctx := context.WithValue(r.Context(), userIDKey, claims.UserID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func UserIDFromContext(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(userIDKey).(int64)
	return id, ok
}
