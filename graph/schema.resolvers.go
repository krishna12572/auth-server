package graph

import (
	"auth-server/ent"
	"auth-server/ent/refreshtoken"
	"auth-server/ent/user"
	"auth-server/graph/model"
	"context"
	"fmt"
	"log"

	"github.com/99designs/gqlgen/graphql"
	"golang.org/x/crypto/bcrypt"
)

type PasswordChecker interface {
	Check(hash, password string) error
}

type BcryptChecker struct{}

func (BcryptChecker) Check(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

var defaultChecker PasswordChecker = BcryptChecker{}

type mutationResolver struct{ *Resolver }
type queryResolver struct{ *Resolver }

func (r *Resolver) Mutation() MutationResolver { return &mutationResolver{r} }
func (r *Resolver) Query() QueryResolver       { return &queryResolver{r} }

func (r *Resolver) checker() PasswordChecker {
	if r.PasswordChecker != nil {
		return r.PasswordChecker
	}
	return defaultChecker
}

func (r *mutationResolver) Login(ctx context.Context, email string, password string) (*model.AuthPayload, error) {
	u, err := r.Client.User.Query().Where(user.EmailEQ(email)).Only(ctx)
	if err != nil {
		if !ent.IsNotFound(err) {
			log.Printf("login: query user: %v", err)
			return nil, graphql.ErrorOnPath(ctx, errInternal)
		}
		// Same work and same answer as a wrong password, so the response does not
		// reveal whether the email is registered.
		_ = r.checker().Check(dummyPasswordHash, password)
		return nil, graphql.ErrorOnPath(ctx, errInvalidCredentials)
	}
	if err := r.checker().Check(u.PasswordHash, password); err != nil {
		return nil, graphql.ErrorOnPath(ctx, errInvalidCredentials)
	}
	payload, err := issueTokens(ctx, r.Client.RefreshToken, u)
	if err != nil {
		log.Printf("login: issue tokens: %v", err)
		return nil, graphql.ErrorOnPath(ctx, errInternal)
	}
	return payload, nil
}

// Refresh rotates a refresh token inside one transaction: the old token is deleted
// and the new one created together, and only one of several concurrent requests
// with the same token can succeed (the others delete 0 rows and are refused).
func (r *mutationResolver) Refresh(ctx context.Context, refreshToken string) (*model.AuthPayload, error) {
	tx, err := r.Client.Tx(ctx)
	if err != nil {
		log.Printf("refresh: begin tx: %v", err)
		return nil, graphql.ErrorOnPath(ctx, errInternal)
	}
	payload, err := rotateRefreshToken(ctx, tx, refreshToken)
	if err != nil {
		_ = tx.Rollback()
		if err != errInvalidRefreshToken {
			log.Printf("refresh: %v", err)
			err = errInternal
		}
		return nil, graphql.ErrorOnPath(ctx, err)
	}
	if err := tx.Commit(); err != nil {
		log.Printf("refresh: commit: %v", err)
		return nil, graphql.ErrorOnPath(ctx, errInternal)
	}
	return payload, nil
}

func (r *mutationResolver) Logout(ctx context.Context, refreshToken string) (bool, error) {
	_, err := r.Client.RefreshToken.Delete().Where(refreshtoken.TokenEQ(hashRefreshToken(refreshToken))).Exec(ctx)
	if err != nil {
		log.Printf("logout: %v", err)
		return false, graphql.ErrorOnPath(ctx, errInternal)
	}
	return true, nil
}

func (r *queryResolver) Me(ctx context.Context) (*model.User, error) {
	tokenStr, ok := ctx.Value(ContextKey("token")).(string)
	if !ok || tokenStr == "" {
		return nil, graphql.ErrorOnPath(ctx, errUnauthenticated)
	}
	claims, err := validateToken(tokenStr)
	if err != nil {
		return nil, graphql.ErrorOnPath(ctx, errInvalidToken)
	}
	userID, err := userIDFromClaims(claims)
	if err != nil {
		return nil, graphql.ErrorOnPath(ctx, errInvalidToken)
	}
	u, err := r.Client.User.Get(ctx, userID)
	if err != nil {
		return nil, graphql.ErrorOnPath(ctx, errInvalidToken)
	}
	return &model.User{ID: fmt.Sprintf("%d", u.ID), Email: u.Email}, nil
}
