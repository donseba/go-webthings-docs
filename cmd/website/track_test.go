package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"donseba/go-webthings-docs/internal/website"

	track "github.com/savage-software-com/track-client"
)

// collector is a stand-in for Track that keeps the events it gets.
type collector struct {
	mu     sync.Mutex
	events []track.Event
}

func (c *collector) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var batch struct {
		Events []track.Event `json:"events"`
	}

	if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)

		return
	}

	c.mu.Lock()
	c.events = append(c.events, batch.Events...)
	c.mu.Unlock()

	w.WriteHeader(http.StatusAccepted)
}

func (c *collector) paths() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	var paths []string
	for _, event := range c.events {
		paths = append(paths, event.Path)
	}

	return paths
}

func TestCountNavigations(t *testing.T) {
	collected := &collector{}
	server := httptest.NewServer(collected)
	t.Cleanup(server.Close)

	tracker, err := track.New(track.Config{Token: "trk_test", Endpoint: server.URL, FlushInterval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}

	// The site gets every request as htmx sent it.
	var boosted []string

	site := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("HX-Boosted") != "" {
			boosted = append(boosted, r.URL.Path)
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html><html><head><title>A page</title></head><body></body></html>"))
	})
	handler := countNavigations(tracker, site)

	visit := func(path string, headers ...string) {
		t.Helper()

		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = "docs.gowebthings.com"
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
		req.Header.Set("Accept-Language", "en")

		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", path, rec.Code)
		}
	}

	visit("/full")
	visit("/navigation", "HX-Request", "true", "HX-Request-Type", "partial", "HX-Target", "main#content")
	visit("/fragment", "HX-Request", "true", "HX-Request-Type", "partial", "HX-Target", "div#cart-popup")

	if err := tracker.Close(context.Background()); err != nil {
		t.Fatal(err)
	}

	paths := collected.paths()
	slices.Sort(paths)

	if !slices.Equal(paths, []string{"/full", "/navigation"}) {
		t.Fatalf("counted %v, want /full and /navigation", paths)
	}

	if len(boosted) != 0 {
		t.Fatalf("the site got HX-Boosted on %v", boosted)
	}
}

// TestTrackingTheSite runs the website as main serves it, with a stand-in
// for Track: a docs navigation counts and still gets its fragment, and the
// footer links to the opt-out page, which the tracker answers.
func TestTrackingTheSite(t *testing.T) {
	collected := &collector{}
	server := httptest.NewServer(collected)
	t.Cleanup(server.Close)

	tracker, err := track.New(track.Config{Token: "trk_test", Endpoint: server.URL, FlushInterval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}

	handler := countNavigations(tracker, website.NewRouterWith(website.Options{OptOutURL: track.DefaultOptOutPath}))

	get := func(host, path string, headers ...string) string {
		t.Helper()

		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = host
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")

		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s%s: status %d", host, path, rec.Code)
		}

		return rec.Body.String()
	}

	fragment := get("docs.gowebthings.com", "/go-webthings/getting-started",
		"HX-Request", "true", "HX-Request-Type", "partial", "HX-Target", "main#content")
	if strings.Contains(fragment, "<html") || !strings.Contains(fragment, "Getting started") {
		t.Fatalf("a navigation got a whole page or no content: %.200q", fragment)
	}

	home := get("gowebthings.com", "/")
	if !strings.Contains(home, `href="/track-opt-out"`) {
		t.Fatal("the footer does not link to the opt-out page")
	}

	if page := get("gowebthings.com", track.DefaultOptOutPath); !strings.Contains(page, "<form") {
		t.Fatalf("the opt-out page has no form: %.200q", page)
	}

	if err := tracker.Close(context.Background()); err != nil {
		t.Fatal(err)
	}

	paths := collected.paths()
	if !slices.Contains(paths, "/go-webthings/getting-started") || !slices.Contains(paths, "/") {
		t.Fatalf("counted %v, want the navigation and the home page", paths)
	}
}

func TestCountNavigationsWithoutToken(t *testing.T) {
	tracker, err := track.New(track.Config{})
	if err != nil {
		t.Fatal(err)
	}

	site := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})

	if tracker.Enabled() {
		t.Fatal("a tracker without a token counts")
	}

	handler := countNavigations(tracker, site)

	req := httptest.NewRequest(http.MethodGet, track.DefaultOptOutPath, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatalf("without a token the site answers %s itself, got %d %q", track.DefaultOptOutPath, rec.Code, rec.Body.String())
	}
}

func TestClientIP(t *testing.T) {
	if clientIP("") != nil {
		t.Fatal("without a header name the tracker should use its trusted proxies")
	}

	fromCloudflare := clientIP("CF-Connecting-IP")

	for _, test := range []struct {
		header, want string
	}{
		{"203.0.113.7", "203.0.113.7"},
		{" 2001:db8::1 ", "2001:db8::1"},
		{"::ffff:203.0.113.7", "203.0.113.7"},
		{"", "192.0.2.1"},
		{"not an address", "192.0.2.1"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "192.0.2.1:52000"

		if test.header != "" {
			req.Header.Set("CF-Connecting-IP", test.header)
		}

		if got := fromCloudflare(req); got != test.want {
			t.Fatalf("CF-Connecting-IP %q: got %q, want %q", test.header, got, test.want)
		}
	}
}

func TestList(t *testing.T) {
	got := list(" 10.0.0.0/8, ,127.0.0.1 ")
	if !slices.Equal(got, []string{"10.0.0.0/8", "127.0.0.1"}) {
		t.Fatalf("list = %v", got)
	}

	if list("") != nil {
		t.Fatal("an empty value is no list")
	}
}
