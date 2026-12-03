package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mxschmitt/playwright-go"
)

// The account the starter's Taskfile creates on a new site.
const (
	starterEmail    = "admin@example.test"
	starterPassword = "change-me-please"
)

// firstSite follows "Tutorial: your first site".
func firstSite(ctx context.Context, t *run) error {
	shell := t.blocks("sh")
	if err := check(len(shell) == 2, "want 2 sh blocks (copy the starter, start it), found %d", len(shell)); err != nil {
		return err
	}

	words := tutorialWords{markdown: t.markdown}

	title := words.after("site title")
	tagline := words.after("tagline")
	newsTitle := words.after("Enter the title")
	welcome := words.quote()

	for name, value := range map[string]string{"site title": title, "tagline": tagline, "news title": newsTitle, "home page text": welcome} {
		if value == "" {
			return fmt.Errorf("the tutorial no longer names the %s", name)
		}
	}

	// Copy the starter, start it.
	for _, block := range shell {
		if err := t.shell(ctx, block); err != nil {
			return err
		}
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

	if err := t.screenshot(page, siteURL+"/", "start.png"); err != nil {
		return err
	}

	// Set up the site.
	if err := signIn(page); err != nil {
		return err
	}

	if err := setUp(t, page, title, tagline); err != nil {
		return err
	}

	// Write the home page, on video, and About us.
	state := filepath.Join(t.work, "signed-in.json")
	if _, err := b.context.StorageState(playwright.BrowserContextStorageStateOptions{Path: playwright.String(state)}); err != nil {
		return err
	}

	if err := t.recordClip(b, state, "home-editor.webp", func(p playwright.Page) error {
		return writePage(p, "Home", welcome)
	}); err != nil {
		return err
	}

	if err := writePage(page, "About us", "Corner Bakery opened in 1952, when Rosa and Piet baked their first loaves in the cellar below the shop. Their grandchildren still bake every morning."); err != nil {
		return err
	}

	// The site as visitors see it, without the admin's "Edit this page".
	visitor, err := b.page(nil)
	if err != nil {
		return err
	}

	if err := expectText(visitor, siteURL+"/", welcome); err != nil {
		return err
	}

	// Post the news.
	if err := postNews(page, newsTitle); err != nil {
		return err
	}

	if err := expectText(visitor, siteURL+"/en/news", newsTitle); err != nil {
		return err
	}

	if err := t.screenshot(visitor, siteURL+"/en/news", "news.png"); err != nil {
		return err
	}

	// Change a template.
	hours, err := t.editTemplate()
	if err != nil {
		return err
	}

	if err := expectText(visitor, siteURL+"/", hours); err != nil {
		return err
	}

	if err := t.elementScreenshot(visitor, siteURL+"/", "footer", "footer.png"); err != nil {
		return err
	}

	if err := t.screenshot(visitor, siteURL+"/", "finished.png"); err != nil {
		return err
	}

	// The terminal, from an empty folder, with the site stopped.
	t.stopServer()

	return t.recordTerminal(ctx, shell, "terminal.gif")
}

func signIn(page playwright.Page) error {
	if _, err := page.Goto(siteURL + "/admin/"); err != nil {
		return err
	}

	if err := page.GetByLabel("Email").Fill(starterEmail); err != nil {
		return err
	}

	if err := page.GetByLabel("Password").Fill(starterPassword); err != nil {
		return err
	}

	return click(page, "Sign in")
}

// setUp follows the five steps of the admin's setup guide, as "Set up the
// site" describes them.
func setUp(t *run, page playwright.Page, title, tagline string) error {
	steps := []func() error{
		func() error { return click(page, "Continue setup") },
		func() error { return click(page, "Start") },

		// 1. Site.
		func() error { return selectOption(page.GetByLabel("Default language"), "en") },
		func() error { return page.GetByLabel("Nederlands (nl)").Uncheck() },
		func() error { return selectOption(page.GetByLabel("Timezone"), "Europe/Amsterdam") },
		func() error { return click(page, "Save languages") },
		func() error { return page.GetByLabel("Site title").Fill(title) },
		func() error { return page.GetByLabel("Tagline").Fill(tagline) },
		func() error { return click(page, "Save and continue") },

		// 2. Theme.
		func() error { return click(page, "Use this theme") },
		func() error { return click(page, "Confirm") },
		func() error { return selectOption(page.GetByLabel("Accent colour"), "forest") },
		func() error { return click(page, "Save colours and settings") },
		// The step as it opens, without the notices of the saves.
		func() error { return t.screenshot(page, siteURL+"/admin/site/guide/theme", "setup-theme.png") },
		func() error { return click(page, "Save and continue") },

		// 3. E-mail.
		func() error { return click(page, "Send a test e-mail") },
		func() error {
			return check(strings.Contains(t.serverLog(), "mail not sent (no sender configured) to="+starterEmail),
				"the test e-mail is not in the log as the tutorial shows it")
		},
		func() error { return click(page, "Next step") },

		// 4. Pages.
		func() error { return tickOnly(page, "module-news", "page-about", "page-contact") },
		func() error { return click(page, "Create the ticked pages") },
		func() error { return click(page, "Next step") },

		// 5. Security.
		func() error { return selectOption(page.GetByLabel("Content-Security-Policy"), "report-only") },
		func() error { return click(page, "Save and continue") },
		func() error { return click(page, "Finish setup") },
	}

	for i, step := range steps {
		if err := step(); err != nil {
			return fmt.Errorf("setup guide, step %d of %d: %w", i+1, len(steps), err)
		}
	}

	return expectText(page, siteURL+"/", title)
}

// tickOnly ticks the pages step's checkboxes of the given keys and unticks
// the others.
func tickOnly(page playwright.Page, keys ...string) error {
	boxes, err := page.Locator(`main input[type=checkbox][name$=".create"]`).All()
	if err != nil {
		return err
	}

	for _, box := range boxes {
		name, err := box.GetAttribute("name")
		if err != nil {
			return err
		}

		want := false

		for _, key := range keys {
			if name == key+".create" {
				want = true
			}
		}

		if err := box.SetChecked(want); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}

	return nil
}

// writePage opens a page in the admin, writes text as its content and
// publishes it.
func writePage(page playwright.Page, title, text string) error {
	if _, err := page.Goto(siteURL + "/admin/pages"); err != nil {
		return err
	}

	link := page.Locator("main a").Filter(playwright.LocatorFilterOptions{HasText: title}).First()
	if err := link.Click(); err != nil {
		return fmt.Errorf("page %s: %w", title, err)
	}

	return writeAndPublish(page, text)
}

func postNews(page playwright.Page, title string) error {
	if _, err := page.Goto(siteURL + "/admin/news"); err != nil {
		return err
	}

	if err := click(page, "New post"); err != nil {
		return err
	}

	if err := page.Locator("main [name=Title]").Fill(title); err != nil {
		return err
	}

	if err := page.GetByLabel("Summary").Fill("The starter that made our name is bubbling again."); err != nil {
		return err
	}

	return writeAndPublish(page, "After a summer off, our sourdough is back on the shelves, every day from Tuesday to Saturday. Come early: the first loaves go at seven.")
}

// writeAndPublish types text into the open editor's content, saves a draft
// and publishes it, as a reader does.
func writeAndPublish(page playwright.Page, text string) error {
	editor := page.Locator("main .ProseMirror").First()

	if err := editor.Click(); err != nil {
		return err
	}

	if err := page.Keyboard().Press("ControlOrMeta+a"); err != nil {
		return err
	}

	if err := page.Keyboard().Type(text, playwright.KeyboardTypeOptions{Delay: playwright.Float(18)}); err != nil {
		return err
	}

	if err := click(page, "Save draft"); err != nil {
		return err
	}

	if err := click(page, "Publish this revision"); err != nil {
		return err
	}

	return confirmIfAsked(page)
}

// editTemplate makes the change of "Change a template": the tutorial's first
// gohtml block is the line to find, its second what it becomes. It returns
// the text the new line adds to the site.
func (t *run) editTemplate() (string, error) {
	blocks := t.blocks("gohtml")
	if err := check(len(blocks) == 2, "want 2 gohtml blocks (the line, the change), found %d", len(blocks)); err != nil {
		return "", err
	}

	find := strings.TrimSpace(blocks[0])
	change := strings.TrimSpace(blocks[1])

	file := filepath.Join(t.dir, "templates", "editorial", "layout.gohtml")

	source, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}

	if n := strings.Count(string(source), find); n != 1 {
		return "", fmt.Errorf("%s has %q %d times, want once", file, find, n)
	}

	if err := os.WriteFile(file, []byte(strings.Replace(string(source), find, change, 1)), 0o644); err != nil {
		return "", err
	}

	added := strings.TrimSpace(strings.TrimPrefix(change, find))
	text := htmlTag.ReplaceAllString(added, "")

	log.Printf("%s: changed %s", t.slug, file)

	return text, nil
}

var htmlTag = regexp.MustCompile(`<[^>]+>`)

// tutorialWords finds the values the tutorial asks the reader to enter, so
// the run enters the same.
type tutorialWords struct {
	markdown string
}

// after returns the first `code` after phrase, such as "site title" in
// "the site title `Corner Bakery`".
func (w tutorialWords) after(phrase string) string {
	m := regexp.MustCompile(regexp.QuoteMeta(phrase) + " `([^`]+)`").FindStringSubmatch(w.markdown)
	if m == nil {
		return ""
	}

	return m[1]
}

// quote returns the tutorial's first block quote: the text it suggests.
func (w tutorialWords) quote() string {
	m := regexp.MustCompile(`(?m)^> (.+)$`).FindStringSubmatch(w.markdown)
	if m == nil {
		return ""
	}

	return strings.TrimSpace(m[1])
}
