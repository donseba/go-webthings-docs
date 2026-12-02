package website

import (
	"context"
	"net/http"
)

// Options configure the website beyond its routes.
type Options struct {
	// OptOutURL is the page where visitors choose not to be counted, which
	// the main site's footer links to. Empty, the footer has no such link.
	OptOutURL string
}

// optionsKey is the context key of the Options of a request.
type optionsKey struct{}

// NewRouterWith is NewRouter with options, which reach the pages through
// the context of each request.
func NewRouterWith(options Options) http.Handler {
	routes := NewRouter()

	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		ctx := context.WithValue(req.Context(), optionsKey{}, options)

		routes.ServeHTTP(w, req.WithContext(ctx))
	})
}

// optionsOf returns the Options NewRouterWith gave req, or none.
func optionsOf(req *http.Request) Options {
	if req == nil {
		return Options{}
	}

	options, _ := req.Context().Value(optionsKey{}).(Options)

	return options
}
