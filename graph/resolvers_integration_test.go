package graph

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"auth-server/ent"
	"auth-server/ent/privacy"
	"auth-server/ent/refreshtoken"
	_ "auth-server/ent/runtime" // registers the privacy policies
	"auth-server/types"
	"auth-server/viewer"

	_ "github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

// Integration tests: the real resolvers against a real PostgreSQL database.
// They run when TEST_DATABASE_URL is set (GitHub Actions sets it), e.g.
//   TEST_DATABASE_URL="host=localhost port=5432 user=auth password=authpassword dbname=authdb_test sslmode=disable"
// Otherwise they are skipped. The database's tables are emptied, so never point
// this at a database you care about.

const (
	testEmail    = "alice@example.com"
	testPassword = "correct horse battery staple"
)

func setupDB(t *testing.T) (*Resolver, *ent.Client) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	t.Setenv("JWT_SECRET", testSecret)

	client, err := ent.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	// Seeding is trusted test code, so it bypasses the privacy rules explicitly.
	ctx := privacy.DecisionContext(context.Background(), privacy.Allow)
	if err := client.Schema.Create(ctx); err != nil {
		t.Fatal(err)
	}
	client.RefreshToken.Delete().ExecX(ctx)
	client.User.Delete().ExecX(ctx)

	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	client.User.Create().SetEmail(types.Email(testEmail)).SetPasswordHash(string(hash)).SaveX(ctx)
	return &Resolver{Client: client}, client
}

func TestLoginDoesNotRevealWhichEmailsExist(t *testing.T) {
	r, _ := setupDB(t)
	ctx := context.Background()

	_, errUnknown := r.Mutation().Login(ctx, "nobody@example.com", testPassword)
	_, errWrongPw := r.Mutation().Login(ctx, testEmail, "wrong password")
	if errUnknown == nil || errWrongPw == nil {
		t.Fatal("bad login succeeded")
	}
	if errUnknown.Error() != errWrongPw.Error() {
		t.Fatalf("different errors reveal registered emails: %q vs %q", errUnknown, errWrongPw)
	}
}

func TestLoginMeRefreshLogout(t *testing.T) {
	r, client := setupDB(t)
	ctx := context.Background()

	p, err := r.Mutation().Login(ctx, testEmail, testPassword)
	if err != nil {
		t.Fatal(err)
	}

	// The database holds only the hash of the refresh token.
	if n := client.RefreshToken.Query().Where(refreshtoken.TokenEQ(p.RefreshToken)).CountX(ctx); n != 0 {
		t.Fatal("refresh token stored in plain text")
	}
	if n := client.RefreshToken.Query().Where(refreshtoken.TokenEQ(hashRefreshToken(p.RefreshToken))).CountX(ctx); n != 1 {
		t.Fatal("refresh token hash not stored")
	}

	claims, err := validateToken(p.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := viewerFromClaims(claims)
	authed := viewer.NewContext(ctx, v)
	me, err := r.Query().Me(authed)
	if err != nil || me.Email != types.Email(testEmail) {
		t.Fatalf("me = %+v, %v", me, err)
	}
	if _, err := r.Query().Me(ctx); err == nil {
		t.Fatal("me without a token succeeded")
	}

	p2, err := r.Mutation().Refresh(ctx, p.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Mutation().Refresh(ctx, p.RefreshToken); err == nil {
		t.Fatal("old refresh token worked twice")
	}

	if ok, err := r.Mutation().Logout(ctx, p2.RefreshToken); err != nil || !ok {
		t.Fatalf("logout = %v, %v", ok, err)
	}
	if _, err := r.Mutation().Refresh(ctx, p2.RefreshToken); err == nil {
		t.Fatal("refresh token worked after logout")
	}
}

func TestExpiredRefreshTokenIsRefused(t *testing.T) {
	r, client := setupDB(t)
	ctx := context.Background()

	u := client.User.Query().OnlyX(ctx)
	token := generateRefreshToken()
	seed := privacy.DecisionContext(ctx, privacy.Allow)
	client.RefreshToken.Create().
		SetToken(hashRefreshToken(token)).
		SetUser(u).
		SetExpiresAt(time.Now().Add(-time.Minute)).
		SaveX(seed)

	if _, err := r.Mutation().Refresh(ctx, token); err == nil {
		t.Fatal("expired refresh token was accepted")
	}
}

func TestConcurrentRefreshOnlyOneWins(t *testing.T) {
	r, _ := setupDB(t)
	ctx := context.Background()

	p, err := r.Mutation().Login(ctx, testEmail, testPassword)
	if err != nil {
		t.Fatal(err)
	}

	const n = 8
	var wg sync.WaitGroup
	var mu sync.Mutex
	wins := 0
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := r.Mutation().Refresh(ctx, p.RefreshToken); err == nil {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("%d of %d concurrent refreshes with the same token succeeded; want exactly 1", wins, n)
	}
}
