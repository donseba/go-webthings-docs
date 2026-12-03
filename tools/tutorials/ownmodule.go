package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"
)

// ownModule follows the tutorial "A module of your own", on the site that
// the tutorial "Visitors and e-mail" leaves.
func ownModule(ctx context.Context, t *run) error {
	sixth, err := t.prerequisite("tutorial-visitors")
	if err != nil {
		return err
	}
	defer sixth.stopServer()
	defer sixth.stopMailpit()

	if err := visitors(ctx, sixth); err != nil {
		return fmt.Errorf("following tutorial-visitors first: %w", err)
	}

	t.dir = sixth.dir
	t.adopt(sixth)

	words := tutorialWords{markdown: t.markdown}

	name := words.after("Enter the **Name**")
	description := words.after("enter the **Description**")
	importLine := regexp.MustCompile("(?s)to the imports, below the others:\\n\\n```go\\n(.*?)```").FindStringSubmatch(t.markdown)
	moduleLine := regexp.MustCompile("(?s)in `siteModules`, below the blog:\\n\\n```go\\n(.*?)```").FindStringSubmatch(t.markdown)
	mutation := regexp.MustCompile("Change `([^`]+)` to `([^`]+)` in the test").FindStringSubmatch(t.markdown)

	if err := check(name != "" && description != "", "the tutorial no longer names the bread"); err != nil {
		return err
	}

	if err := check(importLine != nil && moduleLine != nil && mutation != nil, "the tutorial no longer gives the import, the module's line or the change to the test"); err != nil {
		return err
	}

	shell := t.blocks("sh")
	if err := check(len(shell) == 2, "want 2 sh blocks (the restart and the tests), found %d", len(shell)); err != nil {
		return err
	}

	// The module's files.
	for _, file := range []string{
		"bread/schema/20261204090000_init.sqlite.sql",
		"bread/schema/20261204090000_init.postgres.sql",
		"bread/schema/20261204090000_init.mysql.sql",
		"bread/bread.go",
	} {
		if err := t.writeFromTutorial(file); err != nil {
			return err
		}
	}

	if err := t.appendAllFromTutorial("bread/bread.go"); err != nil {
		return err
	}

	if err := t.insertLineAfter("main.go", `/modules/stats"`, importLine[1]); err != nil {
		return err
	}

	if err := t.insertLineAfter("main.go", `publishing.Module("blog"`, moduleLine[1]); err != nil {
		return err
	}

	t.stopServer()

	if err := t.shell(ctx, shell[0]); err != nil {
		return err
	}

	b, err := newBrowser()
	if err != nil {
		return err
	}
	defer b.close()

	admin, err := b.page(nil)
	if err != nil {
		return err
	}

	if err := signIn(admin); err != nil {
		return err
	}

	h, err := newHand(admin, false)
	if err != nil {
		return err
	}

	// The form, filled in, for its picture; the clip saves the bread.
	today := strconv.Itoa(weekdayNumber(time.Now()))

	if err := h.goTo(siteURL + "/admin/bread"); err != nil {
		return err
	}

	if err := h.click("New bread"); err != nil {
		return err
	}

	if err := fillBread(h, name, today, description); err != nil {
		return err
	}

	if err := t.viewportScreenshot(admin, "form.png"); err != nil {
		return err
	}

	// Today's bread on the home page.
	if err := t.insertAfterFromTutorial("templates/bakery/page.gohtml"); err != nil {
		return err
	}

	state := filepath.Join(t.work, "signed-in.json")
	if _, err := admin.Context().StorageState(playwright.BrowserContextStorageStateOptions{Path: playwright.String(state)}); err != nil {
		return err
	}

	if err := t.recordClip(b, state, "bread.webp", func(h *hand) error {
		return addBread(h, name, today, description)
	}); err != nil {
		return err
	}

	visitor, err := b.page(nil)
	if err != nil {
		return err
	}

	if err := expectText(visitor, siteURL+"/en/", name); err != nil {
		return err
	}

	if err := t.elementScreenshot(visitor, siteURL+"/en/", "main#content", "home.png"); err != nil {
		return err
	}

	// The test passes, fails with the change the tutorial suggests, and
	// passes again.
	test := "bread/bread_test.go"
	if err := t.writeFromTutorial(test); err != nil {
		return err
	}

	if err := t.shell(ctx, shell[1]); err != nil {
		return err
	}

	if err := t.replaceInFile(test, mutation[1], mutation[2]); err != nil {
		return err
	}

	if err := t.shell(ctx, shell[1]); err == nil {
		return fmt.Errorf("the test should fail with %s changed to %s", mutation[1], mutation[2])
	}

	log.Printf("%s: the changed test fails, as the tutorial says", t.slug)

	if err := t.replaceInFile(test, mutation[2], mutation[1]); err != nil {
		return err
	}

	return t.shell(ctx, shell[1])
}

// weekdayNumber numbers the day of t from 1 (Monday) to 7 (Sunday), as the
// bread module does.
func weekdayNumber(t time.Time) int {
	if t.Weekday() == time.Sunday {
		return 7
	}

	return int(t.Weekday())
}

// fillBread fills the open form of a bread.
func fillBread(h *hand, name, day, description string) error {
	if err := h.fill(h.page.Locator("main [name=Name]"), name); err != nil {
		return err
	}

	if err := h.choose(h.page.Locator("main [name=Day]"), day); err != nil {
		return err
	}

	if err := h.clickOn(h.page.Locator("main [name=Description]")); err != nil {
		return err
	}

	return h.typeText(description)
}

// addBread shows the home page without today's bread, writes and publishes
// the bread in the admin, and shows the home page with it.
func addBread(h *hand, name, day, description string) error {
	home := siteURL + "/en/"

	if err := h.goTo(home); err != nil {
		return err
	}

	if err := pageMisses(h.page, "Today's bread"); err != nil {
		return err
	}

	h.pause(2 * time.Second)

	if err := h.goTo(siteURL + "/admin/bread"); err != nil {
		return err
	}

	if err := h.click("New bread"); err != nil {
		return err
	}

	if err := fillBread(h, name, day, description); err != nil {
		return err
	}

	if err := h.click("Save"); err != nil {
		return err
	}

	if err := h.click("Publish"); err != nil {
		return err
	}

	if err := h.confirmIfAsked(); err != nil {
		return err
	}

	if err := h.goTo(home); err != nil {
		return err
	}

	bread := h.page.Locator("section.latest").Filter(playwright.LocatorFilterOptions{HasText: name})
	if err := bread.ScrollIntoViewIfNeeded(); err != nil {
		return err
	}

	h.pause(3 * time.Second)

	return pageShows(h.page, name)
}

// appendAllFromTutorial adds every block the tutorial gives "to the end of
// `file`" to that file, in order.
func (t *run) appendAllFromTutorial(file string) error {
	pattern := regexp.MustCompile("(?s)end of `" + regexp.QuoteMeta(file) + "`:\\n\\n```[a-z]*\\n(.*?)```")

	blocks := pattern.FindAllStringSubmatch(t.markdown, -1)
	if len(blocks) == 0 {
		return fmt.Errorf("the tutorial gives no block to add to %s", file)
	}

	path := filepath.Join(t.dir, file)

	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	text := string(source)

	for _, block := range blocks {
		text = strings.TrimRight(text, "\n") + "\n\n" + block[1]
	}

	log.Printf("%s: added %d blocks to %s", t.slug, len(blocks), file)

	return os.WriteFile(path, []byte(text), 0o644)
}

// insertAfterFromTutorial inserts the block that the tutorial gives for file
// after the line it names ("In `file`, … after `anchor`:"), one level deeper
// than that line.
func (t *run) insertAfterFromTutorial(file string) error {
	pattern := regexp.MustCompile("(?s)In `" + regexp.QuoteMeta(file) + "`, [^\\n`]*after `([^`]+)`:\\n\\n```[a-z]*\\n(.*?)```")

	m := pattern.FindStringSubmatch(t.markdown)
	if m == nil {
		return fmt.Errorf("the tutorial gives no block to insert in %s", file)
	}

	path := filepath.Join(t.dir, file)

	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	lines := strings.Split(string(source), "\n")
	at := -1

	for i, line := range lines {
		if strings.TrimSpace(line) == m[1] {
			if at != -1 {
				return fmt.Errorf("%s has %q more than once", file, m[1])
			}

			at = i
		}
	}

	if at == -1 {
		return fmt.Errorf("%s has no line %q", file, m[1])
	}

	indent := lines[at][:len(lines[at])-len(strings.TrimLeft(lines[at], " "))] + "    "

	var block []string

	for line := range strings.SplitSeq(strings.TrimRight(m[2], "\n"), "\n") {
		block = append(block, indent+line)
	}

	lines = append(lines[:at+1], append(block, lines[at+1:]...)...)

	log.Printf("%s: inserted the block into %s", t.slug, file)

	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
}
