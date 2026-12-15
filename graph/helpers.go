package graph

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"auth-server/viewer"
)

const (
	accessTokenTTL  = time.Hour
	refreshTokenTTL = 24 * time.Hour
)

// Errors returned to API clients. They are deliberately vague: login never says
// whether the email exists, and refresh never says why a token was refused.
var (
	errInvalidCredentials  = errors.New("invalid email or password")
	errInvalidRefreshToken = errors.New("invalid refresh token")
	errUnauthenticated     = errors.New("unauthenticated")
	errInvalidToken        = errors.New("invalid token")
	errInternal            = errors.New("internal error")
)

// dummyPasswordHash is compared against when the email does not exist, so a
// failed login takes about as long as a wrong password (no timing hint).
const dummyPasswordHash = "$2a$10$92IXUNpkjO0rOQ5byMi.Ye4oKoEa3Ro9llC/.og/at2.uheWG/igi"

// jwtSecret is read when used, not at package init: init runs before main()
// loads .env, so a package-level variable would always be empty.
func jwtSecret() []byte {
	return []byte(os.Getenv("JWT_SECRET"))
}

// generateToken signs an access token for the given viewer. The admin flag is
// read from the database at login, so a change takes effect at the next login
// or refresh (at most accessTokenTTL later).
func generateToken(v viewer.Viewer) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": v.UserID,
		"admin":   v.IsAdmin,
		"exp":     time.Now().Add(accessTokenTTL).Unix(),
	})
	return token.SignedString(jwtSecret())
}

// generateRefreshToken returns a random UUIDv4 (122 random bits from crypto/rand).
// Only its SHA-256 hash is stored, see hashRefreshToken.
func generateRefreshToken() string {
	return uuid.New().String()
}

// hashRefreshToken is what the database stores instead of the token itself, so a
// leaked database does not contain usable refresh tokens. The token is random and
// long, so a fast hash is enough (no bcrypt needed, unlike passwords).
func hashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// validateToken accepts only HS256 tokens signed with JWT_SECRET that have a
// valid, unexpired "exp" claim.
func validateToken(tokenStr string) (jwt.MapClaims, error) {
	claims := jwt.MapClaims{}
	parsed, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
		return jwtSecret(), nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, err
	}
	if !parsed.Valid {
		return nil, errInvalidToken
	}
	return claims, nil
}

// viewerFromClaims reads the viewer without panicking on malformed tokens.
// JSON numbers arrive as float64; a missing "admin" claim means not admin.
func viewerFromClaims(claims jwt.MapClaims) (viewer.Viewer, error) {
	id, ok := claims["user_id"].(float64)
	if !ok || id < 1 || id > math.MaxInt32 || id != math.Trunc(id) {
		return viewer.Viewer{}, errInvalidToken
	}
	isAdmin := false
	if raw, present := claims["admin"]; present {
		b, ok := raw.(bool)
		if !ok {
			return viewer.Viewer{}, errInvalidToken
		}
		isAdmin = b
	}
	return viewer.Viewer{UserID: int(id), IsAdmin: isAdmin}, nil
}
