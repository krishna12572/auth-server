// Package viewer holds who is making the current request. AuthMiddleware puts a
// Viewer in the request context after validating the access token; resolvers
// and Ent privacy rules read it from there.
//
// It is its own package (not ent/schema) so that both ent/schema and the
// privacy rules in package rule can import it without an import cycle.
package viewer

import "context"

// Viewer is the authenticated caller.
type Viewer struct {
	UserID  int
	IsAdmin bool
}

type ctxKey struct{}

// NewContext returns a copy of ctx that carries v.
func NewContext(ctx context.Context, v Viewer) context.Context {
	return context.WithValue(ctx, ctxKey{}, v)
}

// FromContext returns the viewer stored in ctx, if any.
func FromContext(ctx context.Context) (Viewer, bool) {
	v, ok := ctx.Value(ctxKey{}).(Viewer)
	return v, ok
}
