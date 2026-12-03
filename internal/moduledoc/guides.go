package moduledoc

import (
	"encoding/json"
	"html/template"
	"io/fs"
)

// Guides are go-webthings' user guides, from its docs/ folder: README.md is
// the table of contents, every other file a guide.
type Guides struct {
	Title   string
	Summary string
	Groups  []GuideGroup
}

// GuideGroup is a heading of the table of contents with its guides.
type GuideGroup struct {
	Name   string
	Guides []Guide
}

// Guide is one guide.
type Guide struct {
	// Slug is the file name without .md, for example "getting-started".
	Slug    string
	Title   string
	Summary string
	Body    template.HTML
	// Sections are the second-level headings of the body, in order: the
	// guide's "On this page".
	Sections []GuideSection `json:",omitempty"`
	// Markdown is the guide's source, served next to its page with .md
	// added to its address, for readers and tools that want plain text.
	Markdown string `json:",omitempty"`
}

// GuideSection is a second-level heading of a guide.
type GuideSection struct {
	// ID is the heading's anchor in the body, without "#".
	ID    string
	Title string
}

// LoadGuides reads the guides file of fsys.
func LoadGuides(fsys fs.FS, file string) (Guides, error) {
	body, err := fs.ReadFile(fsys, file)
	if err != nil {
		return Guides{}, err
	}

	var guides Guides

	err = json.Unmarshal(body, &guides)

	return guides, err
}
