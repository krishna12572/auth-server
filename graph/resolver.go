package graph

// gqlgen runs after Ent (go generate visits ./ent before ./graph).
//go:generate go tool gqlgen generate

import "auth-server/ent"

type Resolver struct {
	Client          *ent.Client
	PasswordChecker PasswordChecker
}
