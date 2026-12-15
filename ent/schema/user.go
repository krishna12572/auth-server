package schema

import (
	"time"

	"entgo.io/contrib/entgql"
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/privacy"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"

	"auth-server/rule"
	"auth-server/types"
)

// User holds the schema definition for the User entity.
type User struct {
	ent.Schema
}

// Fields of the User.
func (User) Fields() []ent.Field {
	return []ent.Field{
		// Validate runs on every create and update, so an invalid address can
		// never be stored, whichever code path writes it.
		field.String("email").
			GoType(types.Email("")).
			Unique().
			Validate(func(s string) error { return types.Email(s).Validate() }).
			Annotations(
				entsql.Annotation{Size: 254},
				entgql.Type("Email"),
			),
		field.String("password_hash").
			Sensitive().
			Annotations(entgql.Skip()),
		field.Bool("is_admin").
			Default(false).
			Annotations(entgql.Skip()),
		field.Time("created_at").
			Default(time.Now).
			Immutable().
			Annotations(entgql.Skip()),
	}
}

// Edges of the User.
func (User) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("refresh_tokens", RefreshToken.Type).
			Annotations(entgql.Skip()),
	}
}

// Policy: admins may mutate any user, users only themselves, anonymous nobody.
func (User) Policy() ent.Policy {
	return privacy.Policy{
		Mutation: privacy.MutationPolicy{
			rule.AllowIfAdmin(),
			rule.AllowUserToMutateSelf(),
			rule.DenyIfNoViewer(),
			privacy.AlwaysDenyRule(),
		},
	}
}
