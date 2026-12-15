package graph

import (
	"context"
	"fmt"
	"time"

	"auth-server/ent"
	"auth-server/ent/refreshtoken"
	"auth-server/graph/model"
)

// issueTokens creates an access token and a new refresh token for u. Only the
// refresh token's hash is saved; the token itself is returned to the client once.
func issueTokens(ctx context.Context, tokens *ent.RefreshTokenClient, u *ent.User) (*model.AuthPayload, error) {
	access, err := generateToken(u.ID)
	if err != nil {
		return nil, fmt.Errorf("sign access token: %w", err)
	}
	refresh := generateRefreshToken()
	_, err = tokens.Create().
		SetToken(hashRefreshToken(refresh)).
		SetUser(u).
		SetExpiresAt(time.Now().Add(refreshTokenTTL)).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("save refresh token: %w", err)
	}
	return &model.AuthPayload{AccessToken: access, RefreshToken: refresh}, nil
}

// rotateRefreshToken swaps a valid refresh token for a new pair inside tx.
// It returns errInvalidRefreshToken for unknown, expired or already-used tokens.
func rotateRefreshToken(ctx context.Context, tx *ent.Tx, refreshToken string) (*model.AuthPayload, error) {
	rt, err := tx.RefreshToken.Query().
		Where(refreshtoken.TokenEQ(hashRefreshToken(refreshToken))).
		WithUser().
		Only(ctx)
	if ent.IsNotFound(err) {
		return nil, errInvalidRefreshToken
	}
	if err != nil {
		return nil, fmt.Errorf("query refresh token: %w", err)
	}

	// Delete only if the token is still there and unexpired. If another request
	// used it a moment ago, this deletes 0 rows and the token is refused.
	n, err := tx.RefreshToken.Delete().
		Where(refreshtoken.ID(rt.ID), refreshtoken.ExpiresAtGT(time.Now())).
		Exec(ctx)
	if err != nil {
		return nil, fmt.Errorf("delete refresh token: %w", err)
	}
	if n != 1 {
		return nil, errInvalidRefreshToken
	}
	return issueTokens(ctx, tx.RefreshToken, rt.Edges.User)
}
