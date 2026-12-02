package main

import (
	"context"
	"net/http"
	"strings"

	track "github.com/savage-software-com/track-client"
)

// navigation marks a request that countNavigations passes on as a page view.
type navigation struct{}

// countNavigations counts the site's htmx navigations as page views. Its
// links load a page into #content with hx-get and push the page's address,
// which the tracker would take for a fragment of a page it counted already.
// It counts boosted requests, so these reach it as boosted; the site still
// gets them as htmx sent them.
func countNavigations(tracker *track.Tracker, next http.Handler) http.Handler {
	if !tracker.Enabled() {
		return next
	}

	counted := tracker.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Context().Value(navigation{}) != nil {
			r = r.Clone(r.Context())
			r.Header.Del("HX-Boosted")
		}

		next.ServeHTTP(w, r)
	}))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isNavigation(r) {
			r = r.Clone(context.WithValue(r.Context(), navigation{}, true))
			r.Header.Set("HX-Boosted", "true")
		}

		counted.ServeHTTP(w, r)
	})
}

// isNavigation reports whether r is an htmx request that replaces the
// page's content. htmx 4 names the target by its tag and id, such as
// main#content.
func isNavigation(r *http.Request) bool {
	if r.Header.Get("HX-Request") != "true" || r.Header.Get("HX-Boosted") == "true" {
		return false
	}

	return strings.HasSuffix(r.Header.Get("HX-Target"), "#content")
}

// list splits a comma-separated value, such as TRACK_TRUSTED_PROXIES, and
// leaves out empty parts.
func list(value string) []string {
	var parts []string

	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}

	return parts
}
