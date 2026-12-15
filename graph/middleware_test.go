package graph

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"auth-server/viewer"
)

// runMiddleware sends one request through AuthMiddleware and reports the status
// code and the viewer the next handler saw (if any).
func runMiddleware(t *testing.T, authHeader string) (int, viewer.Viewer, bool) {
	t.Helper()
	var (
		got       viewer.Viewer
		hasViewer bool
	)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, hasViewer = viewer.FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodPost, "/query", nil)
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	rec := httptest.NewRecorder()
	AuthMiddleware(next).ServeHTTP(rec, req)
	return rec.Code, got, hasViewer
}

func TestMiddlewareValidTokenSetsViewer(t *testing.T) {
	t.Setenv("JWT_SECRET", testSecret)
	tok, _ := generateToken(viewer.Viewer{UserID: 42, IsAdmin: true})
	code, v, ok := runMiddleware(t, "Bearer "+tok)
	if code != http.StatusOK || !ok || v != (viewer.Viewer{UserID: 42, IsAdmin: true}) {
		t.Fatalf("code=%d viewer=%+v ok=%v; want 200 and admin user 42", code, v, ok)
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
