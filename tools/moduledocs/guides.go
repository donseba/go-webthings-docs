package main

import (
	"fmt"
	"html"
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"donseba/go-webthings-docs/internal/moduledoc"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

var guideFile = regexp.MustCompile(`^([a-z0-9-]+)\.md$`)

// guides reads go-webthings' docs/: README.md is the table of contents, with
// a heading per group and a list of links to the guides in reading order.
func guides(root string) (moduledoc.Guides, error) {
	dir := filepath.Join(root, "docs")

	source, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		return moduledoc.Guides{}, err
	}

	doc := markdown.Parser().Parse(text.NewReader(source))

	var (
		result moduledoc.Guides
		group  *moduledoc.GuideGroup
	)

	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		switch node := n.(type) {
		case *ast.Heading:
			if node.Level == 1 {
				result.Title = plain(node, source)

				continue
			}

			result.Groups = append(result.Groups, moduledoc.GuideGroup{Name: plain(node, source)})
			group = &result.Groups[len(result.Groups)-1]
		case *ast.Paragraph:
			if result.Summary == "" && group == nil {
				result.Summary = plain(node, source)
			}
		case *ast.List:
			if group == nil {
				continue
			}

			for _, slug := range listedGuides(node) {
				guide, err := readGuide(dir, slug)
				if os.IsNotExist(err) {
					fmt.Printf("guide %s.md is in the table of contents but does not exist yet\n", slug)

					continue
				}

				if err != nil {
					return moduledoc.Guides{}, fmt.Errorf("%s.md: %w", slug, err)
				}

				group.Guides = append(group.Guides, guide)
			}
		}
	}

	return result, nil
}

// listedGuides are the guides a table of contents list links to.
func listedGuides(list *ast.List) []string {
	var slugs []string

	_ = ast.Walk(list, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		link, ok := n.(*ast.Link)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}

		if m := guideFile.FindStringSubmatch(string(link.Destination)); m != nil {
			slugs = append(slugs, m[1])
		}

		return ast.WalkSkipChildren, nil
	})

	return slugs
}

func readGuide(dir, slug string) (moduledoc.Guide, error) {
	file := filepath.Join(dir, slug+".md")

	doc, err := readMarkdown(file, "docs")
	if err != nil {
		return moduledoc.Guide{}, err
	}

	if doc.title == "" {
		return moduledoc.Guide{}, fmt.Errorf("no title")
	}

	source, err := os.ReadFile(file)
	if err != nil {
		return moduledoc.Guide{}, err
	}

	body := localAssets(doc.body)

	return moduledoc.Guide{
		Slug:     slug,
		Title:    doc.title,
		Summary:  doc.summary,
		Body:     body,
		Sections: sections(body),
		Markdown: string(source),
	}, nil
}

var (
	sectionHeading = regexp.MustCompile(`<h2 id="([^"]+)">(.*?)</h2>`)
	htmlTag        = regexp.MustCompile(`<[^>]+>`)
)

// sections lists the second-level headings of a rendered guide, with the
// anchors goldmark gave them.
func sections(body template.HTML) []moduledoc.GuideSection {
	var result []moduledoc.GuideSection

	for _, m := range sectionHeading.FindAllStringSubmatch(string(body), -1) {
		title := html.UnescapeString(htmlTag.ReplaceAllString(m[2], ""))

		result = append(result, moduledoc.GuideSection{ID: m[1], Title: title})
	}

	return result
}

// docsAssets is where the images of the guides live, such as a tutorial's
// screenshots: on the docs website, so the Markdown shows them on GitHub too.
const docsAssets = "https://docs.gowebthings.com/assets/"

// localAssets points the images on the docs website at the copy of the host
// that serves the guide, so a local docs server shows its own images.
func localAssets(body template.HTML) template.HTML {
	local := strings.ReplaceAll(string(body), `src="`+docsAssets, `src="/assets/`)

	//nolint:gosec // only an address prefix of generated, escaped HTML changes.
	return template.HTML(local)
}
