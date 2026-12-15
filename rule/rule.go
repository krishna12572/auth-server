// Package rule holds the Ent privacy rules used by the policies declared in
// ent/schema. The rules need the generated Ent types (mutations, predicates),
// and the generated code imports ent/schema, so the rules live here to avoid an
// import cycle. This is the layout Ent's own privacy examples use.
//
// Every denial uses privacy.Denyf with a reason, so a caller can tell "not
// logged in" from "not your data" from "admins may only revoke tokens".
package rule

import (
	"context"

	"entgo.io/ent"
	"entgo.io/ent/privacy"

	gen "auth-server/ent"
	"auth-server/ent/refreshtoken"
	"auth-server/ent/user"
	"auth-server/viewer"
)

// The rules use Ent's generic privacy API (entgo.io/ent/privacy) with a type
// check on the mutation, instead of the generated auth-server/ent/privacy
// package: that package only exists after code generation, and the schema
// (which imports these rules) must compile before generation can run.

// DenyIfNoViewer denies any mutation made without an authenticated viewer.
// Trusted server code that must act without one (for example seeding data)
// uses privacy.DecisionContext(ctx, privacy.Allow) explicitly.
func DenyIfNoViewer() privacy.MutationRule {
	return privacy.MutationRuleFunc(func(ctx context.Context, m ent.Mutation) error {
		if _, ok := viewer.FromContext(ctx); !ok {
			return privacy.Denyf("%s %s denied: no authenticated viewer in context", m.Op(), m.Type())
		}
		return privacy.Skip
	})
}

// AllowIfAdmin allows any mutation when the viewer is an admin.
func AllowIfAdmin() privacy.MutationRule {
	return privacy.MutationRuleFunc(func(ctx context.Context, m ent.Mutation) error {
		if v, ok := viewer.FromContext(ctx); ok && v.IsAdmin {
			return privacy.Allow
		}
		return privacy.Skip
	})
}

// AllowAdminToRevokeTokens lets admins delete any refresh token (revoke a
// session). For every other operation it gives admins no extra power: the
// decision falls through to AllowUserToMutateOwnTokens, so an admin can create
// tokens only for themselves (when they log in). An admin who could create a
// token for any user could log in as that user (impersonation, OWASP A01
// Broken Access Control).
func AllowAdminToRevokeTokens() privacy.MutationRule {
	return privacy.MutationRuleFunc(func(ctx context.Context, mut ent.Mutation) error {
		m, ok := mut.(*gen.RefreshTokenMutation)
		if !ok {
			return privacy.Denyf("unexpected mutation type %T", mut)
		}
		v, ok := viewer.FromContext(ctx)
		if !ok || !v.IsAdmin {
			return privacy.Skip
		}
		if m.Op().Is(ent.OpDelete | ent.OpDeleteOne) {
			return privacy.Allow
		}
		return privacy.Skip
	})
}

// AllowUserToMutateSelf lets a user update or delete their own user row.
// Bulk operations are limited to the viewer's own row by adding a predicate,
// so "update all users" by a normal user touches only themselves.
func AllowUserToMutateSelf() privacy.MutationRule {
	return privacy.MutationRuleFunc(func(ctx context.Context, mut ent.Mutation) error {
		m, ok := mut.(*gen.UserMutation)
		if !ok {
			return privacy.Denyf("unexpected mutation type %T", mut)
		}
		v, ok := viewer.FromContext(ctx)
		if !ok {
			return privacy.Skip
		}
		switch {
		case m.Op().Is(ent.OpCreate):
			return privacy.Denyf("only admins can create users")
		case m.Op().Is(ent.OpUpdateOne | ent.OpDeleteOne):
			if id, exists := m.ID(); exists && id == v.UserID {
				return privacy.Allow
			}
			return privacy.Denyf("user %d may not modify another user", v.UserID)
		default: // OpUpdate, OpDelete (bulk)
			m.Where(user.ID(v.UserID))
			return privacy.Allow
		}
	})
}

// AllowUserToMutateOwnTokens lets a user create, update or delete refresh
// tokens that belong to them. It compares the token's owner (the user edge)
// with the viewer, never the token's own ID.
func AllowUserToMutateOwnTokens() privacy.MutationRule {
	return privacy.MutationRuleFunc(func(ctx context.Context, mut ent.Mutation) error {
		m, ok := mut.(*gen.RefreshTokenMutation)
		if !ok {
			return privacy.Denyf("unexpected mutation type %T", mut)
		}
		v, ok := viewer.FromContext(ctx)
		if !ok {
			return privacy.Skip
		}
		if m.Op().Is(ent.OpCreate) {
			if owner, exists := m.UserID(); exists && owner == v.UserID {
				return privacy.Allow
			}
			return privacy.Denyf("user %d may only create refresh tokens for themselves", v.UserID)
		}
		// Update or delete: restrict the mutation to tokens owned by the viewer.
		// Tokens of other users are simply not matched (0 rows affected).
		if owner, exists := m.UserID(); exists && owner != v.UserID {
			return privacy.Denyf("user %d may not move a refresh token to another user", v.UserID)
		}
		m.Where(refreshtoken.HasUserWith(user.ID(v.UserID)))
		return privacy.Allow
	})
}
