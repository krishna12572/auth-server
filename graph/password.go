package graph

import "golang.org/x/crypto/bcrypt"

// This file is not managed by gqlgen. gqlgen rewrites schema.resolvers.go on
// every "go generate" and comments out anything that is not a resolver, so
// helpers like the password checker live here instead.

type PasswordChecker interface {
	Check(hash, password string) error
}

type BcryptChecker struct{}

func (BcryptChecker) Check(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

var defaultChecker PasswordChecker = BcryptChecker{}

func (r *Resolver) checker() PasswordChecker {
	if r.PasswordChecker != nil {
		return r.PasswordChecker
	}
	return defaultChecker
}
