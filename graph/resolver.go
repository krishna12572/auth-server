package graph

import "auth-server/ent"

type Resolver struct {
	Client          *ent.Client
	PasswordChecker PasswordChecker
}
