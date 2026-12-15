package graph

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"auth-server/ent/schema"
)

// runMiddleware sends one request through AuthMiddleware and reports the status
// code and the viewer the next handler saw (if any).
func runMiddleware(t *testing.T, authHeader string) (int, schema.ViewerContext, bool) {
	t.Helper()
	var (
		viewer    schema.ViewerContext
		hasViewer bool
	)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		viewer, hasViewer = schema.ViewerFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodPost, "/query", nil)
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	rec := httptest.NewRecorder()
	AuthMiddleware(next).ServeHTTP(rec, req)
	return rec.Code, viewer, hasViewer
}

func TestMiddlewareValidTokenSetsViewer(t *testing.T) {
	t.Setenv("JWT_SECRET", testSecret)
	tok, _ := generateToken(42)
	code, v, ok := runMiddleware(t, "Bearer "+tok)
	if code != http.StatusOK || !ok || v.UserID != 42 || v.IsAdmin {
		t.Fatalf("code=%d viewer=%+v ok=%v; want 200 and user 42, not admin", code, v, ok)
	}
}

func TestMiddlewareNoHeaderIsAnonymous(t *testing.T) {
	code, _, ok := runMiddleware(t, "")
	if code != http.StatusOK || ok {
		t.Fatalf("code=%d hasViewer=%v; want 200 with no viewer", code, ok)
	}
}

func TestMiddlewareRejectsBadTokens(t *testing.T) {
	t.Setenv("JWT_SECRET", testSecret)
	for _, h := range []string{
		"Bearer not-a-jwt",
		"Bearer ",
		"Basic dXNlcjpwYXNz",
		"bearer lowercase-scheme",
	} {
		code, _, ok := runMiddleware(t, h)
		if code != http.StatusUnauthorized || ok {
			t.Errorf("header %q: code=%d hasViewer=%v; want 401 and no viewer", h, code, ok)
		}
	}
}
