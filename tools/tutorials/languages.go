package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"
)

// languages follows the tutorial "Two languages", on the site that the
// tutorial "Working together" leaves.
func languages(ctx context.Context, t *run) error {
	fourth, err := t.prerequisite("tutorial-together")
	if err != nil {
		return err
	}
	defer fourth.stopServer()

	if err := together(ctx, fourth); err != nil {
		return fmt.Errorf("following tutorial-together first: %w", err)
	}

	t.dir = fourth.dir
	t.adopt(fourth)

	words := tutorialWords{markdown: t.markdown}

	siteTitle := words.after("enter the **Site title**")
	tagline := words.after("the **Tagline**")
	titles := words.all("Enter the **Title**")
	summaries := words.all("the **Summary**")
	location := words.after("the **Location**")
	post := words.after("Open **News**, choose")
	event := words.after("Open **Agenda**, choose")
	home := words.quote()
	pages := pageTranslations(t.markdown)

	if err := check(siteTitle != "" && tagline != "" && location != "" && post != "" && event != "" && home != "", "the tutorial no longer names the site's texts, the post, the event or the home page's text"); err != nil {
		return err
	}

	if err := check(len(titles) == 3 && len(summaries) == 2 && len(pages) == 3, "want 3 titles, 2 summaries and 3 pages, found %d, %d and %d", len(titles), len(summaries), len(pages)); err != nil {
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

	if err := addDutch(h, siteTitle, tagline); err != nil {
		return err
	}

	visitor, err := b.page(nil)
	if err != nil {
		return err
	}

	// Not found until the home page has a Dutch title.
	response, err := visitor.Goto(siteURL + "/nl/")
	if err != nil {
		return err
	}

	if err := check(response.Status() == http.StatusNotFound, "/nl/ should be not found before the home page is translated, status %d", response.Status()); err != nil {
		return err
	}

	// The home page, on video: not found, the translation, the Dutch home
	// page.
	state := filepath.Join(t.work, "signed-in.json")
	if _, err := admin.Context().StorageState(playwright.BrowserContextStorageStateOptions{Path: playwright.String(state)}); err != nil {
		return err
	}

	if err := t.recordClip(b, state, "home.webp", func(h *hand) error {
		return translateHome(h, titles[0], home)
	}); err != nil {
		return err
	}

	// The other pages.
	for _, page := range pages {
		text := ""
		if page.english == "About us" {
			text = "Corner Bakery is een bakkerij op de hoek van de straat, sinds 1952. We bakken alles zelf, elke ochtend vanaf vier uur."
		}

		if err := translatePage(h, page.english, page.dutch, text); err != nil {
			return fmt.Errorf("%s: %w", page.english, err)
		}
	}

	if err := translatePost(h, post, titles[1], summaries[0]); err != nil {
		return err
	}

	if err := translateEvent(h, event, titles[2], summaries[1], location); err != nil {
		return err
	}

	// What the Dutch visitor sees.
	for _, page := range pages {
		if err := expectText(visitor, siteURL+"/nl/", page.dutch); err != nil {
			return err
		}
	}

	nieuws := siteURL + "/nl/" + slug(pages[1].dutch)
	if err := expectText(visitor, nieuws, titles[1]); err != nil {
		return err
	}

	workshops := siteURL + "/nl/" + slug(pages[2].dutch)
	if err := expectText(visitor, workshops, titles[2]); err != nil {
		return err
	}

	for _, text := range []string{"zaterdag"} {
		if err := pageShows(visitor, text); err != nil {
			return err
		}
	}

	if err := pageMisses(visitor, "Croissants from scratch"); err != nil {
		return err
	}

	// The language switch.
	if err := t.insertFromTutorial("templates/bakery/layout.gohtml"); err != nil {
		return err
	}

	if err := t.appendFromTutorial("templates/bakery/assets/site.css"); err != nil {
		return err
	}

	if _, err := visitor.Goto(siteURL + "/en/news"); err != nil {
		return err
	}

	href, err := visitor.Locator(`.languages a[hreflang=nl]`).GetAttribute("href")
	if err != nil {
		return err
	}

	if err := check(href == "/nl/"+slug(pages[1].dutch), "the switch on /en/news should lead to /nl/%s, not %s", slug(pages[1].dutch), href); err != nil {
		return err
	}

	// The theme's own texts.
	changes := regexp.MustCompile("In `([^`]+)`, change `([^`]+)` to `([^`]+)`").FindAllStringSubmatch(t.markdown, -1)
	if err := check(len(changes) == 2, "want 2 changes of the templates, found %d", len(changes)); err != nil {
		return err
	}

	for _, change := range changes {
		if err := t.replaceInFile(change[1], change[2], change[3]); err != nil {
			return err
		}
	}

	if err := t.appendFromTutorial("translations/nl.po"); err != nil {
		return err
	}

	// Before the restart, the Dutch page still shows the English text.
	if err := expectText(visitor, siteURL+"/nl/", "Fresh from the oven"); err != nil {
		return err
	}

	shell := t.blocks("sh")
	if err := check(len(shell) == 1, "want 1 sh block (the restart), found %d", len(shell)); err != nil {
		return err
	}

	t.stopServer()

	if err := t.shell(ctx, shell[0]); err != nil {
		return err
	}

	for _, want := range []struct{ url, text string }{
		{siteURL + "/nl/", "Vers uit de oven"},
		{siteURL + "/nl/", "Open van dinsdag tot zaterdag"},
		{siteURL + "/en/", "Fresh from the oven"},
	} {
		if err := expectText(visitor, want.url, want.text); err != nil {
			return err
		}
	}

	if err := t.screenshot(visitor, siteURL+"/nl/", "home-nl.png"); err != nil {
		return err
	}

	// The workshop in Dutch.
	if _, err := visitor.Goto(workshops); err != nil {
		return err
	}

	link, err := visitor.Locator("main a").Filter(playwright.LocatorFilterOptions{HasText: titles[2]}).First().GetAttribute("href")
	if err != nil {
		return err
	}

	return t.elementScreenshot(visitor, siteURL+link, "main#content", "workshop-nl.png")
}

// addDutch ticks Nederlands under Site settings and fills the Dutch site
// texts.
func addDutch(h *hand, siteTitle, tagline string) error {
	if err := h.goTo(siteURL + "/admin/site"); err != nil {
		return err
	}

	exact := playwright.PageGetByLabelOptions{Exact: playwright.Bool(true)}

	if err := h.tick(h.page.GetByLabel("Nederlands (nl)", exact)); err != nil {
		return err
	}

	if err := h.clickOn(h.page.Locator("form:has([name=Locales]) button[type=submit]")); err != nil {
		return err
	}

	if err := h.goTo(siteURL + "/admin/site"); err != nil {
		return err
	}

	ticked, err := h.page.GetByLabel("Nederlands (nl)", exact).IsChecked()
	if err != nil {
		return err
	}

	if err := check(ticked, "Nederlands should be ticked after saving"); err != nil {
		return err
	}

	if err := languageTab(h); err != nil {
		return err
	}

	texts := h.page.Locator("form[action*='/site/text']")

	if err := h.fill(texts.Locator("[name=Title]"), siteTitle); err != nil {
		return err
	}

	if err := h.fill(texts.Locator("[name=Tagline]"), tagline); err != nil {
		return err
	}

	return h.clickOn(texts.Locator("button[type=submit]"))
}

// translateHome translates the home page, as "The home page in Dutch" says:
// the Dutch address not found, the translation, the Dutch home page.
func translateHome(h *hand, title, text string) error {
	if err := h.goTo(siteURL + "/nl/"); err != nil {
		return err
	}

	h.pause(2 * time.Second)

	if err := openItem(h, "/admin/pages", "Home"); err != nil {
		return err
	}

	if err := h.fill(h.page.Locator("main [name=Title]"), title); err != nil {
		return err
	}

	if err := writeAndPublish(h, text); err != nil {
		return err
	}

	if err := h.goTo(siteURL + "/nl/"); err != nil {
		return err
	}

	h.pause(3 * time.Second)

	return pageShows(h.page, title)
}

// translatePage gives the page english a Dutch title and, when text is not
// empty, content, and publishes it.
func translatePage(h *hand, english, dutch, text string) error {
	if err := openItem(h, "/admin/pages", english); err != nil {
		return err
	}

	if err := h.fill(h.page.Locator("main [name=Title]"), dutch); err != nil {
		return err
	}

	if text != "" {
		return writeAndPublish(h, text)
	}

	return publish(h)
}

// translatePost translates the news post english.
func translatePost(h *hand, english, title, summary string) error {
	if err := openItem(h, "/admin/news", english); err != nil {
		return err
	}

	if err := h.fill(h.page.Locator("main [name=Title]"), title); err != nil {
		return err
	}

	if err := h.fill(h.page.GetByLabel("Summary"), summary); err != nil {
		return err
	}

	return writeAndPublish(h, "Na een zomer vrij ligt ons zuurdesem weer in de schappen, elke dag van dinsdag tot zaterdag. Kom op tijd: de eerste broden gaan om zeven uur.")
}

// translateEvent translates the event english and, as the agenda asks for
// a review, submits, approves and publishes it.
func translateEvent(h *hand, english, title, summary, location string) error {
	if err := openItem(h, "/admin/agenda", english); err != nil {
		return err
	}

	for _, field := range []struct{ name, value string }{
		{"Title", title},
		{"Summary", summary},
		{"Location", location},
	} {
		if err := h.fill(h.page.Locator("main [name="+field.name+"]"), field.value); err != nil {
			return fmt.Errorf("%s: %w", field.name, err)
		}
	}

	if err := h.click("Save draft"); err != nil {
		return err
	}

	if err := h.click("Submit for review"); err != nil {
		return err
	}

	if err := h.tick(h.page.GetByLabel("Publish this revision now")); err != nil {
		return err
	}

	if err := h.click("Approve"); err != nil {
		return err
	}

	return h.confirmIfAsked()
}

// openItem opens the item titled title in the admin's list at path, in its
// Dutch tab.
func openItem(h *hand, path, title string) error {
	if err := h.goTo(siteURL + path); err != nil {
		return err
	}

	item := h.page.Locator("main a").Filter(playwright.LocatorFilterOptions{HasText: title}).First()
	if err := h.clickOn(item); err != nil {
		return fmt.Errorf("%s in %s: %w", title, path, err)
	}

	return languageTab(h)
}

// languageTab chooses the tab Nederlands of the open editor.
func languageTab(h *hand) error {
	tab := h.page.Locator(`main nav[aria-label="Content language"] a`).Filter(playwright.LocatorFilterOptions{HasText: "Nederlands"}).First()
	if err := h.clickOn(tab); err != nil {
		return fmt.Errorf("the tab Nederlands: %w", err)
	}

	return nil
}

// pageTranslation is a row of the tutorial's table of pages.
type pageTranslation struct {
	english, dutch string
}

// pageTranslations reads the table of pages and their Dutch titles.
func pageTranslations(markdown string) []pageTranslation {
	var rows []pageTranslation

	for _, m := range regexp.MustCompile("(?m)^\\| ([^|`]+?) \\| `([^`]+)` \\|$").FindAllStringSubmatch(markdown, -1) {
		rows = append(rows, pageTranslation{english: m[1], dutch: m[2]})
	}

	return rows
}

// slug is the web address made from a title, for the simple titles of the
// tutorials.
func slug(title string) string {
	return strings.ReplaceAll(strings.ToLower(title), " ", "-")
}

// pageMisses checks that the open page does not show text.
func pageMisses(page playwright.Page, text string) error {
	body, err := page.Locator("body").TextContent()
	if err != nil {
		return err
	}

	return check(!strings.Contains(body, text), "%s shows %q", page.URL(), text)
}

// insertFromTutorial inserts the block that the tutorial gives for file
// before the line it names ("In `file`, … before `anchor`:"), one level
// deeper than that line.
func (t *run) insertFromTutorial(file string) error {
	pattern := regexp.MustCompile("(?s)In `" + regexp.QuoteMeta(file) + "`, [^\\n`]*before `([^`]+)`:\\n\\n```[a-z]*\\n(.*?)```")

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
	block := []string{""}

	for line := range strings.SplitSeq(strings.TrimRight(m[2], "\n"), "\n") {
		block = append(block, indent+line)
	}

	lines = append(lines[:at], append(block, lines[at:]...)...)

	log.Printf("%s: inserted the block into %s", t.slug, file)

	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
}

// appendFromTutorial adds the block that the tutorial gives "to the end of
// `file`" to that file.
func (t *run) appendFromTutorial(file string) error {
	pattern := regexp.MustCompile("(?s)end of `" + regexp.QuoteMeta(file) + "`:\\n\\n```[a-z]*\\n(.*?)```")

	m := pattern.FindStringSubmatch(t.markdown)
	if m == nil {
		return fmt.Errorf("the tutorial gives no block to add to %s", file)
	}

	path := filepath.Join(t.dir, file)

	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	text := strings.TrimRight(string(source), "\n") + "\n\n" + m[1]

	log.Printf("%s: added to %s", t.slug, file)

	return os.WriteFile(path, []byte(text), 0o644)
}

// replaceInFile changes from to to in file, which must have from once.
func (t *run) replaceInFile(file, from, to string) error {
	path := filepath.Join(t.dir, file)

	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	if n := strings.Count(string(source), from); n != 1 {
		return fmt.Errorf("%s has %q %d times, want once", file, from, n)
	}

	log.Printf("%s: changed %s", t.slug, file)

	return os.WriteFile(path, []byte(strings.Replace(string(source), from, to, 1)), 0o644)
}
