package website

import (
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGuidesData(t *testing.T) {
	if len(guideDocs.order) == 0 {
		t.Fatal("no guides loaded from deploy/website/docs/guides")
	}

	for _, guide := range guideDocs.order {
		if guide.Title == "" || guide.Summary == "" || guide.Body == "" {
			t.Errorf("%s: missing title, summary or body", guide.Slug)
		}
	}
}

func TestGuidesOverview(t *testing.T) {
	code, body := get(t, "docs.gowebthings.com", guidesBase, false)
	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}

	rail := `href="/go-webthings" hx-get="/go-webthings" hx-target="#content" hx-push-url="true" aria-current="true"`
	if !strings.Contains(body, rail) {
		t.Fatal("rail should mark go-webthings")
	}

	for _, guide := range guideDocs.order {
		if !strings.Contains(body, `href="`+guidesBase+"/"+guide.Slug+`"`) {
			t.Fatalf("overview is missing %s", guide.Slug)
		}
	}
}

func TestGuidePages(t *testing.T) {
	for _, guide := range guideDocs.order {
		path := guidesBase + "/" + guide.Slug

		t.Run(path, func(t *testing.T) {
			code, body := get(t, "docs.gowebthings.com", path, false)
			if code != http.StatusOK {
				t.Fatalf("status %d", code)
			}

			for _, want := range []string{
				html.EscapeString(guide.Title),
				`<link rel="canonical" href="https://docs.gowebthings.com` + path + `">`,
				`href="` + path + `" hx-get="` + path + `" hx-target="#content" hx-push-url="true" aria-current="page"`,
			} {
				if !strings.Contains(body, want) {
					t.Fatalf("page is missing %q", want)
				}
			}

			if strings.Contains(body, `href="wt-`) {
				t.Fatal("generated cross-site links must be resolved")
			}
		})
	}
}

func TestResolveLinks(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	req.Host = "docs.rocketweb.nl:8080"

	got := resolveLinks(req, `<a href="wt-modules:/publishing">x</a> <a href="wt-docs:/go-webthings/templates#layout">y</a>`)
	want := `<a href="http://modules.rocketweb.nl:8080/publishing">x</a> <a href="http://docs.rocketweb.nl:8080/go-webthings/templates#layout">y</a>`

	if string(got) != want {
		t.Fatalf("resolveLinks:\n got %s\nwant %s", got, want)
	}
}

func TestGuideMarkdown(t *testing.T) {
	for _, guide := range guideDocs.order {
		path := guidesBase + "/" + guide.Slug + ".md"

		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Host = "docs.gowebthings.com"

			rec := httptest.NewRecorder()
			NewRouter().ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status %d", rec.Code)
			}

			if got := rec.Header().Get("Content-Type"); got != "text/markdown; charset=utf-8" {
				t.Fatalf("content type %q", got)
			}

			if rec.Body.String() != guide.Markdown || !strings.HasPrefix(guide.Markdown, "# ") {
				t.Fatal("the body should be the guide's Markdown source")
			}

			_, page := get(t, "docs.gowebthings.com", guidesBase+"/"+guide.Slug, false)
			if !strings.Contains(page, `href="`+path+`"`) {
				t.Fatal("the page should link to its Markdown")
			}
		})
	}
}

func TestGuideSections(t *testing.T) {
	for _, guide := range guideDocs.order {
		if len(guide.Sections) < 2 {
			continue
		}

		_, body := get(t, "docs.gowebthings.com", guidesBase+"/"+guide.Slug, false)

		for _, section := range guide.Sections {
			if !strings.Contains(body, `<a href="#`+section.ID+`">`) || !strings.Contains(body, `id="`+section.ID+`"`) {
				t.Errorf("%s: On this page misses #%s, or the body has no such heading", guide.Slug, section.ID)
			}
		}
	}
}

func TestGuidesWhereToStart(t *testing.T) {
	_, body := get(t, "docs.gowebthings.com", guidesBase, false)

	for _, slug := range []string{"tutorial-first-site", "choosing"} {
		if _, ok := guideDocs.groups[slug]; !ok {
			t.Fatalf("Where to start links to %s, which is not a guide", slug)
		}

		if !strings.Contains(body, `href="`+guidesBase+"/"+slug) {
			t.Fatalf("Where to start should link to %s", slug)
		}
	}
}

func TestLLMSText(t *testing.T) {
	for _, host := range []string{"docs.gowebthings.com", "gowebthings.com"} {
		req := httptest.NewRequest(http.MethodGet, "/llms.txt", nil)
		req.Host = host

		rec := httptest.NewRecorder()
		NewRouter().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "# go-webthings\n") {
			t.Fatalf("%s/llms.txt: status %d", host, rec.Code)
		}

		body := rec.Body.String()

		for _, guide := range guideDocs.order {
			want := "(https://docs.gowebthings.com" + guidesBase + "/" + guide.Slug + ".md)"
			if !strings.Contains(body, want) {
				t.Fatalf("%s/llms.txt misses %s", host, want)
			}
		}

		for _, module := range moduleSite.modules {
			if !strings.Contains(body, "(https://modules.gowebthings.com/"+module.Slug+")") {
				t.Fatalf("%s/llms.txt misses the module %s", host, module.Slug)
			}
		}
	}
}
