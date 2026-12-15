package schema_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"auth-server/ent"
	"auth-server/ent/privacy"
	_ "auth-server/ent/runtime" // registers the privacy policies
	"auth-server/types"
	"auth-server/viewer"

	_ "github.com/lib/pq"
)

// Policy tests run the generated Ent client against PostgreSQL, because privacy
// rules run inside real mutations. They need TEST_DATABASE_URL (GitHub Actions
// and "make test" set it) and are skipped otherwise. Email type tests that need
// no database are in types/email_test.go.

type fixture struct {
	client            *ent.Client
	alice, bob, admin *ent.User
	aliceTok, bobTok  *ent.RefreshToken
	anon, asAlice     context.Context
	asAdmin, asBob    context.Context
	system            context.Context
}

func setup(t *testing.T) fixture {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping policy tests")
	}
	client, err := ent.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })

	f := fixture{client: client}
	// Trusted setup code bypasses the rules explicitly.
	f.system = privacy.DecisionContext(context.Background(), privacy.Allow)
	if err := client.Schema.Create(f.system); err != nil {
		t.Fatal(err)
	}
	client.RefreshToken.Delete().ExecX(f.system)
	client.User.Delete().ExecX(f.system)

	mk := func(email string, admin bool) *ent.User {
		return client.User.Create().SetEmail(types.Email(email)).SetPasswordHash("x").SetIsAdmin(admin).SaveX(f.system)
	}
	f.alice, f.bob, f.admin = mk("alice@example.com", false), mk("bob@example.com", false), mk("admin@example.com", true)
	tok := func(u *ent.User, value string) *ent.RefreshToken {
		return client.RefreshToken.Create().SetToken(value).SetUser(u).SetExpiresAt(time.Now().Add(time.Hour)).SaveX(f.system)
	}
	f.aliceTok, f.bobTok = tok(f.alice, "alice-token-hash"), tok(f.bob, "bob-token-hash")

	f.anon = context.Background()
	f.asAlice = viewer.NewContext(context.Background(), viewer.Viewer{UserID: f.alice.ID})
	f.asBob = viewer.NewContext(context.Background(), viewer.Viewer{UserID: f.bob.ID})
	f.asAdmin = viewer.NewContext(context.Background(), viewer.Viewer{UserID: f.admin.ID, IsAdmin: true})
	return f
}

func mustDeny(t *testing.T, what string, err error, reason string) {
	t.Helper()
	if !errors.Is(err, privacy.Deny) {
		t.Errorf("%s: err = %v; want a privacy denial", what, err)
		return
	}
	if reason != "" && !strings.Contains(err.Error(), reason) {
		t.Errorf("%s: denial %q does not explain itself (want it to mention %q)", what, err, reason)
	}
}

func mustAllow(t *testing.T, what string, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("%s: err = %v; want allowed", what, err)
	}
}

func TestUserPolicy(t *testing.T) {
	f := setup(t)
	c := f.client

	mustAllow(t, "user updates themselves", c.User.UpdateOneID(f.alice.ID).SetPasswordHash("new").Exec(f.asAlice))
	mustDeny(t, "user updates another user", c.User.UpdateOneID(f.bob.ID).SetPasswordHash("new").Exec(f.asAlice), "may not modify another user")
	mustDeny(t, "user deletes another user", c.User.DeleteOneID(f.bob.ID).Exec(f.asAlice), "may not modify another user")
	mustDeny(t, "user creates a user", c.User.Create().SetEmail("eve@example.com").SetPasswordHash("x").Exec(f.asAlice), "only admins")
	mustDeny(t, "anonymous updates a user", c.User.UpdateOneID(f.alice.ID).SetPasswordHash("new").Exec(f.anon), "no authenticated viewer")

	mustAllow(t, "admin updates another user", c.User.UpdateOneID(f.bob.ID).SetPasswordHash("by-admin").Exec(f.asAdmin))
	mustAllow(t, "admin creates a user", c.User.Create().SetEmail("carol@example.com").SetPasswordHash("x").Exec(f.asAdmin))

	// A bulk update by a normal user is narrowed to their own row.
	n, err := c.User.Update().SetPasswordHash("bulk").Save(f.asAlice)
	mustAllow(t, "user bulk update", err)
	if n != 1 {
		t.Errorf("user bulk update changed %d rows; want 1 (only themselves)", n)
	}
	if got := c.User.GetX(f.system, f.bob.ID).PasswordHash; got == "bulk" {
		t.Error("user bulk update changed another user's row")
	}
}

func TestRefreshTokenPolicy(t *testing.T) {
	f := setup(t)
	c := f.client
	exp := time.Now().Add(time.Hour)

	mustAllow(t, "user creates own token",
		c.RefreshToken.Create().SetToken("a2").SetUserID(f.alice.ID).SetExpiresAt(exp).Exec(f.asAlice))
	mustDeny(t, "user creates a token for another user",
		c.RefreshToken.Create().SetToken("a3").SetUserID(f.bob.ID).SetExpiresAt(exp).Exec(f.asAlice), "only create refresh tokens for themselves")
	mustDeny(t, "anonymous creates a token",
		c.RefreshToken.Create().SetToken("a4").SetUserID(f.alice.ID).SetExpiresAt(exp).Exec(f.anon), "no authenticated viewer")

	// Admins must not be able to mint sessions for other users (impersonation).
	mustDeny(t, "admin creates a token for another user",
		c.RefreshToken.Create().SetToken("a5").SetUserID(f.bob.ID).SetExpiresAt(exp).Exec(f.asAdmin), "")
	// ...but can create their own (needed to log in) and revoke anyone's.
	mustAllow(t, "admin creates own token",
		c.RefreshToken.Create().SetToken("a6").SetUserID(f.admin.ID).SetExpiresAt(exp).Exec(f.asAdmin))
	mustAllow(t, "admin revokes another user's token", c.RefreshToken.DeleteOneID(f.bobTok.ID).Exec(f.asAdmin))

	// A user cannot delete someone else's token: the rule narrows the delete to
	// the viewer's own tokens, so the row is not found and stays in place.
	err := c.RefreshToken.DeleteOneID(f.aliceTok.ID).Exec(f.asBob)
	if err == nil {
		t.Error("user deleted another user's token")
	}
	if _, err := c.RefreshToken.Get(f.system, f.aliceTok.ID); err != nil {
		t.Errorf("alice's token is gone after bob tried to delete it: %v", err)
	}
	mustAllow(t, "user deletes own token", c.RefreshToken.DeleteOneID(f.aliceTok.ID).Exec(f.asAlice))
}

func TestEmailIsValidatedOnWrite(t *testing.T) {
	f := setup(t)
	err := f.client.User.Create().SetEmail("user..name@example.com").SetPasswordHash("x").Exec(f.system)
	if err == nil {
		t.Fatal("invalid email was stored: the field validator did not run on write")
	}
	if !ent.IsValidationError(err) {
		t.Errorf("err = %v; want an Ent validation error", err)
	}
}
