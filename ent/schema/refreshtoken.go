package schema

import (
	"entgo.io/contrib/entgql"
	"entgo.io/ent"
	"entgo.io/ent/privacy"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"

	"auth-server/rule"
)

// RefreshToken holds the schema definition for the RefreshToken entity.
type RefreshToken struct {
	ent.Schema
}

// Fields of the RefreshToken.
func (RefreshToken) Fields() []ent.Field {
	return []ent.Field{
		// SHA-256 of the token; the token itself is never stored.
		field.String("token").
			Unique().
			Sensitive(),
		field.Time("expires_at"),
	}
}

// Edges of the RefreshToken. The inverse of User.refresh_tokens.
func (RefreshToken) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("refresh_tokens").
			Unique().
			Required(),
	}
}

// Annotations: refresh tokens are never exposed through GraphQL.
func (RefreshToken) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entgql.Skip(entgql.SkipAll),
	}
}

// Policy: users may manage only their own tokens; admins may additionally
// revoke (delete) anyone's tokens, but never create them for others.
func (RefreshToken) Policy() ent.Policy {
	return privacy.Policy{
		Mutation: privacy.MutationPolicy{
			rule.AllowAdminToRevokeTokens(),
			rule.AllowUserToMutateOwnTokens(),
			rule.DenyIfNoViewer(),
			privacy.AlwaysDenyRule(),
		},
	}
}
