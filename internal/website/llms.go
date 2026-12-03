package website

import (
	"fmt"
	"net/http"
	"strings"
)

// llmsText serves /llms.txt (https://llmstxt.org): an index of the guides,
// the modules and the packages for language models and other tools. The
// guides link to their Markdown source, the rest to their pages.
func llmsText(w http.ResponseWriter, r *http.Request) {
	docs := docsHomeURL(r)
	modules := modulesHomeURL(r)

	var b strings.Builder

	b.WriteString("# go-webthings\n\n")

	if summary := guideDocs.guides.Summary; summary != "" {
		fmt.Fprintf(&b, "> %s\n\n", summary)
	}

	fmt.Fprintf(&b, "Every guide is also Markdown: add .md to its address, as in the links below. Try the demo at https://demo.gowebthings.com.\n")

	for _, group := range guideDocs.guides.Groups {
		fmt.Fprintf(&b, "\n## %s\n\n", group.Name)

		for _, guide := range group.Guides {
			fmt.Fprintf(&b, "- [%s](%s%s/%s.md): %s\n", guide.Title, docs, guidesBase, guide.Slug, guide.Summary)
		}
	}

	b.WriteString("\n## Modules\n\n")

	for _, module := range moduleSite.modules {
		fmt.Fprintf(&b, "- [%s](%s/%s): %s\n", module.Name, modules, module.Slug, module.Summary)
	}

	b.WriteString("\n## Packages\n\nThe packages go-webthings is built on; each works on its own in a net/http application.\n\n")

	for _, element := range elements() {
		fmt.Fprintf(&b, "- [%s](%s/%s): %s\n", element.Slug, docs, element.Slug, element.Description)
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}
