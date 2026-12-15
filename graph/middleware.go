package graph

import (
	"net/http"
	"strings"

	"auth-server/viewer"
)

// AuthMiddleware validates the access token once per request and, if it is
// valid, stores the caller as a viewer.Viewer. Resolvers and Ent privacy
// policies read the viewer from the context; they never parse tokens themselves.
//
//   - No Authorization header: the request continues as anonymous (login and
//     refresh must work without a token).
//   - A header that is present but invalid: 401, so a client with a broken or
//     expired token finds out immediately instead of being treated as anonymous.
func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if header == "" {
			next.ServeHTTP(w, r)
			return
		}

		tokenStr, ok := strings.CutPrefix(header, "Bearer ")
		if !ok || tokenStr == "" {
			http.Error(w, `{"error":"invalid authorization header"}`, http.StatusUnauthorized)
			return
		}
		claims, err := validateToken(tokenStr)
		if err != nil {
			http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
			return
		}
		v, err := viewerFromClaims(claims)
		if err != nil {
			http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
			return
		}

		ctx := viewer.NewContext(r.Context(), v)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
