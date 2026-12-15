package graph

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"auth-server/viewer"
)

// These tests call the real functions in helpers.go and resolvers (no copies).

const testSecret = "test-secret-that-is-at-least-32-characters-long"

func TestAccessTokenRoundTrip(t *testing.T) {
	t.Setenv("JWT_SECRET", testSecret)
	tok, err := generateToken(viewer.Viewer{UserID: 42})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := validateToken(tok)
	if err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	v, err := viewerFromClaims(claims)
	if err != nil || v.UserID != 42 || v.IsAdmin {
		t.Fatalf("viewer = %+v, %v; want user 42, not admin", v, err)
	}
}

func TestAccessTokenRejectsWrongSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", testSecret)
	tok, _ := generateToken(viewer.Viewer{UserID: 1})
	t.Setenv("JWT_SECRET", "a-completely-different-secret-of-32-plus-chars")
	if _, err := validateToken(tok); err == nil {
		t.Fatal("token signed with another secret was accepted")
	}
}

func TestAccessTokenRejectsExpired(t *testing.T) {
	t.Setenv("JWT_SECRET", testSecret)
	expired := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": 1, "exp": time.Now().Add(-time.Minute).Unix(),
	})
	s, _ := expired.SignedString([]byte(testSecret))
	if _, err := validateToken(s); err == nil {
		t.Fatal("expired token was accepted")
	}
}

func TestAccessTokenRequiresExpiry(t *testing.T) {
	t.Setenv("JWT_SECRET", testSecret)
	noExp := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": 1})
	s, _ := noExp.SignedString([]byte(testSecret))
	if _, err := validateToken(s); err == nil {
		t.Fatal("token without exp was accepted (it would never expire)")
	}
}

func TestAccessTokenRejectsTampered(t *testing.T) {
	t.Setenv("JWT_SECRET", testSecret)
	tok, _ := generateToken(viewer.Viewer{UserID: 1})
	parts := strings.Split(tok, ".")
	// Swap the payload for another user's payload, keeping the old signature.
	other, _ := generateToken(viewer.Viewer{UserID: 2})
	parts[1] = strings.Split(other, ".")[1]
	if _, err := validateToken(strings.Join(parts, ".")); err == nil {
		t.Fatal("tampered token was accepted")
	}
}

func TestAccessTokenRejectsOtherAlgorithms(t *testing.T) {
	t.Setenv("JWT_SECRET", testSecret)
	claims := jwt.MapClaims{"user_id": 1, "exp": time.Now().Add(time.Hour).Unix()}

	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := validateToken(none); err == nil {
		t.Fatal(`"alg: none" token was accepted`)
	}
	hs512, _ := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString([]byte(testSecret))
	if _, err := validateToken(hs512); err == nil {
		t.Fatal("HS512 token was accepted; only HS256 is allowed")
	}
}

func TestAdminClaimRoundTrip(t *testing.T) {
	t.Setenv("JWT_SECRET", testSecret)
	tok, _ := generateToken(viewer.Viewer{UserID: 5, IsAdmin: true})
	claims, err := validateToken(tok)
	if err != nil {
		t.Fatal(err)
	}
	v, err := viewerFromClaims(claims)
	if err != nil || v != (viewer.Viewer{UserID: 5, IsAdmin: true}) {
		t.Fatalf("viewer = %+v, %v; want admin user 5", v, err)
	}
}

func TestViewerFromClaimsNeverPanics(t *testing.T) {
	bad := []jwt.MapClaims{
		{},
		{"user_id": "1"},
		{"user_id": 1.5},
		{"user_id": float64(0)},
		{"user_id": float64(-3)},
		{"user_id": nil},
		{"user_id": 1e20},
		{"user_id": float64(1), "admin": "true"}, // admin must be a real bool
	}
	for _, c := range bad {
		if _, err := viewerFromClaims(c); err == nil {
			t.Errorf("claims %v accepted", c)
		}
	}
	v, err := viewerFromClaims(jwt.MapClaims{"user_id": float64(7)})
	if err != nil || v != (viewer.Viewer{UserID: 7}) {
		t.Errorf("user_id 7 -> %+v, %v", v, err)
	}
}

func TestRefreshTokensAreRandomAndStoredHashed(t *testing.T) {
	a, b := generateRefreshToken(), generateRefreshToken()
	if a == b {
		t.Fatal("two refresh tokens are equal")
	}
	h := hashRefreshToken(a)
	if h == a || len(h) != 64 {
		t.Fatalf("hash %q is not a SHA-256 hex digest of the token", h)
	}
	if hashRefreshToken(a) != h {
		t.Fatal("hash is not deterministic")
	}
	if hashRefreshToken(b) == h {
		t.Fatal("different tokens have the same hash")
	}
}

func TestBcryptChecker(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct horse"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	c := BcryptChecker{}
	if err := c.Check(string(hash), "correct horse"); err != nil {
		t.Fatalf("right password rejected: %v", err)
	}
	if err := c.Check(string(hash), "wrong"); err == nil {
		t.Fatal("wrong password accepted")
	}
	if err := c.Check(dummyPasswordHash, "anything-else"); err == nil {
		t.Fatal("dummy hash accepted an arbitrary password")
	}
}
