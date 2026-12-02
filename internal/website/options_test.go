package website

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFooterLinksToOptOut(t *testing.T) {
	link := `<a href="/track-opt-out">don't count my visits</a>`

	for _, test := range []struct {
		name    string
		handler http.Handler
		want    bool
	}{
		{"with an opt-out page", NewRouterWith(Options{OptOutURL: "/track-opt-out"}), true},
		{"without one", NewRouter(), false},
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = "gowebthings.com"
		rec := httptest.NewRecorder()
		test.handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", test.name, rec.Code)
		}

		if got := strings.Contains(rec.Body.String(), link); got != test.want {
			t.Fatalf("%s: footer link %v, want %v", test.name, got, test.want)
		}
	}
}
