// Command tutorials follows the tutorials in go-webthings' docs/ folder the
// way a reader would, and makes their images on the way.
//
// Each tutorial runs in a new, empty folder. The commands come from the
// tutorial's own ```sh blocks, so the text and the run cannot drift apart:
// a step that no longer works stops the run with an error. The steps in the
// browser follow the tutorial's instructions with Playwright, which also takes
// the screenshots and records the clips; VHS records the terminal.
//
//	go run . -webthings ../../../go-webthings -out ../../deploy/website/docs/assets/tutorials
//
// It needs Go, Task, VHS and ffmpeg on the PATH, and port 8092 free; the
// first run downloads Playwright's Chromium.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

// tutorial is one tutorial of docs/: its file's name without .md, and the
// function that follows it.
type tutorial struct {
	slug string
	run  func(ctx context.Context, t *run) error
}

var tutorials = []tutorial{
	{slug: "tutorial-first-site", run: firstSite},
	{slug: "tutorial-own-design", run: ownDesign},
	{slug: "tutorial-agenda", run: agenda},
	{slug: "tutorial-together", run: together},
	{slug: "tutorial-languages", run: languages},
	{slug: "tutorial-visitors", run: visitors},
	{slug: "tutorial-own-module", run: ownModule},
	{slug: "tutorial-online", run: online},
	{slug: "tutorial-one-package", run: onePackage},
}

func main() {
	webthings := flag.String("webthings", "../../../go-webthings", "the go-webthings checkout whose docs/ holds the tutorials")
	out := flag.String("out", "../../deploy/website/docs/assets/tutorials", "where each tutorial's images go, in a folder per tutorial")
	only := flag.String("only", "", "follow only this tutorial, such as tutorial-first-site")
	keep := flag.Bool("keep", false, "keep the work folders, for looking at what a run left")
	starter := flag.String("starter", "", "a go-webthings-clone checkout to copy instead of gonew's released starter, to follow a tutorial with an unreleased change of the starter")
	core := flag.Bool("core", false, "use the go-webthings checkout of -webthings in the site instead of the released version, to follow a tutorial with an unreleased change of go-webthings")
	flag.Parse()

	checkout := ""

	if *core {
		dir, err := filepath.Abs(*webthings)
		if err != nil {
			log.Fatal(err)
		}

		checkout = dir
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ran := 0

	for _, tut := range tutorials {
		if *only != "" && tut.slug != *only {
			continue
		}

		if err := follow(ctx, tut, *webthings, *out, *starter, checkout, *keep); err != nil {
			log.Fatalf("%s: %v", tut.slug, err)
		}

		ran++
	}

	if ran == 0 {
		log.Fatalf("no tutorial %q", *only)
	}
}

// follow runs one tutorial in a new work folder and writes its images to
// out/<name>, where name is the slug without "tutorial-".
func follow(ctx context.Context, tut tutorial, webthings, out, starter, core string, keep bool) error {
	source, err := os.ReadFile(filepath.Join(webthings, "docs", tut.slug+".md"))
	if err != nil {
		return err
	}

	work, err := os.MkdirTemp("", tut.slug+"-")
	if err != nil {
		return err
	}

	if keep {
		log.Printf("%s: work folder %s", tut.slug, work)
	} else {
		defer func() {
			_ = os.RemoveAll(work)
		}()
	}

	// Absolute: VHS writes its recording from the work folder.
	images, err := filepath.Abs(filepath.Join(out, trimTutorial(tut.slug)))
	if err != nil {
		return err
	}

	if err := os.MkdirAll(images, 0o755); err != nil {
		return err
	}

	t := &run{
		slug:     tut.slug,
		markdown: string(source),
		work:     work,
		dir:      work,
		images:   images,
		starter:  starter,
		core:     core,
		docs:     filepath.Join(webthings, "docs"),
	}
	defer t.stopServer()
	defer t.stopMailpit()

	if err := tut.run(ctx, t); err != nil {
		return err
	}

	log.Printf("%s: done, images in %s", tut.slug, images)

	return nil
}

func trimTutorial(slug string) string {
	return strings.TrimPrefix(slug, "tutorial-")
}

// check returns an error with the step's name when ok is false.
func check(ok bool, format string, args ...any) error {
	if ok {
		return nil
	}

	return fmt.Errorf(format, args...)
}

// prerequisite returns the run of the tutorial slug that t builds on, in the
// same work folder and without images: following it gives the site that t
// starts from.
func (t *run) prerequisite(slug string) (*run, error) {
	source, err := os.ReadFile(filepath.Join(t.docs, slug+".md"))
	if err != nil {
		return nil, err
	}

	images := filepath.Join(t.work, "prerequisite-images")
	if err := os.MkdirAll(images, 0o755); err != nil {
		return nil, err
	}

	return &run{
		slug:     t.slug + " (" + slug + ")",
		markdown: string(source),
		work:     t.work,
		dir:      t.work,
		images:   images,
		starter:  t.starter,
		core:     t.core,
		docs:     t.docs,
		quick:    true,
	}, nil
}
