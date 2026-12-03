package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/mxschmitt/playwright-go"
)

// onePackage follows the tutorial "One package in your own app", which
// needs no site: an app of its own gets go-partial and htmx.
func onePackage(ctx context.Context, t *run) error {
	shell := t.blocks("sh")
	if err := check(len(shell) == 5, "want 5 sh blocks, found %d", len(shell)); err != nil {
		return err
	}

	// The app as it is.
	if err := t.shell(ctx, shell[0]); err != nil {
		return err
	}

	if err := t.writeFromTutorial("board.go"); err != nil {
		return err
	}

	if err := t.writeNthFromTutorial("main.go", 0); err != nil {
		return err
	}

	if err := t.shell(ctx, shell[1]); err != nil {
		return err
	}

	b, err := newBrowser()
	if err != nil {
		return err
	}
	defer b.close()

	page, err := b.page(nil)
	if err != nil {
		return err
	}

	// Without htmx a form loads the whole page again.
	if err := addOrder(page, "Ann Lee", "Rye bread"); err != nil {
		return err
	}

	reloaded, err := page.Evaluate(`() => window.tutorialMarker === undefined`)
	if err != nil {
		return err
	}

	if err := check(reloaded == true, "the app without htmx should load the page again after a form"); err != nil {
		return err
	}

	// A layout and templates.
	for _, file := range []string{"templates/layout.gohtml", "templates/orders.gohtml", "templates/list.gohtml"} {
		if err := t.writeFromTutorial(file); err != nil {
			return err
		}
	}

	if err := t.writeNthFromTutorial("main.go", 1); err != nil {
		return err
	}

	t.stopServer()

	if err := t.shell(ctx, shell[2]); err != nil {
		return err
	}

	if err := expectText(page, appURL+"/", "Ruth Fisher: Walnut bread"); err != nil {
		return err
	}

	// Only the list, with htmx.
	if err := t.insertFromTutorial("templates/layout.gohtml"); err != nil {
		return err
	}

	changes := regexp.MustCompile("(?i)change `([^`]+)` to `([^`]+)`").FindAllStringSubmatch(t.markdown, -1)
	if err := check(len(changes) == 2, "want 2 changes of the list's forms, found %d", len(changes)); err != nil {
		return err
	}

	for _, change := range changes {
		if err := t.replaceInFile("templates/list.gohtml", change[1], change[2]); err != nil {
			return err
		}
	}

	// The app fills the top of the window only.
	t.clipHeight = 380

	if err := t.recordClip(b, "", "orders.webp", ordersClip); err != nil {
		return err
	}

	if err := t.shell(ctx, shell[3]); err != nil {
		return err
	}

	// The test.
	if err := t.writeFromTutorial("main_test.go"); err != nil {
		return err
	}

	if err := t.shell(ctx, shell[4]); err != nil {
		return err
	}

	t.stopServer()

	return nil
}

// addOrder marks the page, so a later check sees whether it loaded again,
// and adds an order with the form.
func addOrder(page playwright.Page, customer, item string) error {
	if _, err := page.Goto(appURL + "/"); err != nil {
		return err
	}

	if _, err := page.Evaluate(`() => { window.tutorialMarker = true }`); err != nil {
		return err
	}

	if err := page.Locator("[name=customer]").Fill(customer); err != nil {
		return err
	}

	if err := page.Locator("[name=item]").Fill(item); err != nil {
		return err
	}

	if err := click(page, "Add"); err != nil {
		return err
	}

	return pageShows(page, customer+": "+item)
}

// ordersClip adds an order and finishes the first one with htmx, and checks
// that the page did not load again.
func ordersClip(h *hand) error {
	if err := h.goTo(appURL + "/"); err != nil {
		return err
	}

	if _, err := h.page.Evaluate(`() => { window.tutorialMarker = true }`); err != nil {
		return err
	}

	h.pause(time.Second)

	if err := h.fill(h.page.Locator("[name=customer]"), "Ben Clark"); err != nil {
		return err
	}

	if err := h.fill(h.page.Locator("[name=item]"), "Spelt bread"); err != nil {
		return err
	}

	if err := h.click("Add"); err != nil {
		return err
	}

	if err := pageShows(h.page, "Ben Clark: Spelt bread"); err != nil {
		return err
	}

	first := h.page.Locator("#orders li").First().Locator("button")
	if err := h.clickOn(first); err != nil {
		return err
	}

	if err := pageShows(h.page, "(done)"); err != nil {
		return err
	}

	h.pause(2 * time.Second)

	kept, err := h.page.Evaluate(`() => window.tutorialMarker === true`)
	if err != nil {
		return err
	}

	return check(kept == true, "with htmx the page should not load again")
}

// writeNthFromTutorial writes file with the tutorial's block number n for
// it, counting from 0, for a file the tutorial gives more than once.
func (t *run) writeNthFromTutorial(file string, n int) error {
	pattern := regexp.MustCompile("(?s)`" + regexp.QuoteMeta(file) + "`[^`\\n]*:\\n\\n```[a-z]*\\n(.*?)```")

	blocks := pattern.FindAllStringSubmatch(t.markdown, -1)
	if n >= len(blocks) {
		return fmt.Errorf("the tutorial gives %d code blocks for %s, not %d", len(blocks), file, n+1)
	}

	path := filepath.Join(t.dir, file)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	log.Printf("%s: wrote %s (block %d)", t.slug, file, n+1)

	return os.WriteFile(path, []byte(blocks[n][1]), 0o644)
}
