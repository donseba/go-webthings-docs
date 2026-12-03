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

// ownDesign follows the tutorial "Your own design", on the site that the
// tutorial "Your first site" leaves.
func ownDesign(ctx context.Context, t *run) error {
	first, err := t.prerequisite("tutorial-first-site")
	if err != nil {
		return err
	}
	defer first.stopServer()

	if err := firstSite(ctx, first); err != nil {
		return fmt.Errorf("following tutorial-first-site first: %w", err)
	}

	t.dir = first.dir

	shell := t.blocks("sh")
	if err := check(len(shell) == 2, "want 2 sh blocks (the folders, the restart), found %d", len(shell)); err != nil {
		return err
	}

	// A theme of your own.
	if err := t.shell(ctx, shell[0]); err != nil {
		return err
	}

	if err := t.writeFromTutorial("templates/bakery/theme.json"); err != nil {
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

	if err := signIn(page); err != nil {
		return err
	}

	if err := useTheme(page, "bakery"); err != nil {
		return err
	}

	// The layout, the stylesheet, the pages and the news.
	for _, file := range []string{
		"templates/bakery/layout.gohtml",
		"templates/bakery/assets/site.css",
		"templates/bakery/partials/card.gohtml",
		"templates/bakery/page.gohtml",
		"templates/bakery/news/list.gohtml",
		"templates/bakery/news/post.gohtml",
	} {
		if err := t.writeFromTutorial(file); err != nil {
			return err
		}
	}

	visitor, err := b.page(nil)
	if err != nil {
		return err
	}

	if err := expectText(visitor, siteURL+"/", "Fresh from the oven"); err != nil {
		return err
	}

	if err := t.screenshot(visitor, siteURL+"/en/news", "news.png"); err != nil {
		return err
	}

	// A logo.
	logo, err := t.logo(b, "corner-bakery-logo.png")
	if err != nil {
		return err
	}

	if err := uploadLogo(page, logo); err != nil {
		return err
	}

	if _, err := visitor.Goto(siteURL + "/"); err != nil {
		return err
	}

	logos, err := visitor.Locator(".brand img").Count()
	if err != nil {
		return err
	}

	if err := check(logos == 1, "the masthead should show the logo"); err != nil {
		return err
	}

	if err := t.screenshot(visitor, siteURL+"/", "finished.png"); err != nil {
		return err
	}

	// Settings for editors, on video.
	state := filepath.Join(t.work, "signed-in.json")
	if _, err := b.context.StorageState(playwright.BrowserContextStorageStateOptions{Path: playwright.String(state)}); err != nil {
		return err
	}

	if err := t.recordClip(b, state, "settings.webp", changeSettings); err != nil {
		return err
	}

	// And back to the bakery's own, as the tutorial asks.
	words := tutorialWords{markdown: t.markdown}

	accent := words.after("**Accent colour**")
	headings := words.after("and **Headings**")

	if err := check(accent != "" && headings != "", "the tutorial no longer says which settings to set back"); err != nil {
		return err
	}

	if err := setThemeSettings(page, accent, headings); err != nil {
		return err
	}

	// When a template is wrong.
	return t.makeMistake(visitor)
}

// useTheme makes the theme in folder name the active one, as "Use this
// theme" and its confirmation do.
func useTheme(page playwright.Page, name string) error {
	if _, err := page.Goto(siteURL + "/admin/theme"); err != nil {
		return err
	}

	use := page.Locator(fmt.Sprintf(`form:has(input[name=theme][value=%q]) button`, name)).First()
	if err := use.Click(); err != nil {
		return fmt.Errorf("choosing %s with Use this theme: %w", name, err)
	}

	return click(page, "Confirm")
}

// uploadLogo uploads file under Media and chooses it as the logo under Site
// settings.
func uploadLogo(page playwright.Page, file string) error {
	if _, err := page.Goto(siteURL + "/admin/media"); err != nil {
		return err
	}

	if err := page.GetByLabel("File").SetInputFiles(file); err != nil {
		return err
	}

	if err := click(page, "Upload"); err != nil {
		return err
	}

	if _, err := page.Goto(siteURL + "/admin/site"); err != nil {
		return err
	}

	logo := page.GetByLabel("Logo", playwright.PageGetByLabelOptions{Exact: playwright.Bool(true)})

	options, err := logo.Locator("option").AllTextContents()
	if err != nil {
		return err
	}

	name := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	chosen := ""

	for _, option := range options {
		if strings.Contains(option, name) {
			chosen = option
		}
	}

	if chosen == "" {
		return fmt.Errorf("the Logo list has no %s: %q", name, options)
	}

	if _, err := logo.SelectOption(playwright.SelectOptionValues{Labels: &[]string{chosen}}); err != nil {
		return err
	}

	save := page.Locator("form:has([name=Logo]) button[type=submit]").Filter(playwright.LocatorFilterOptions{HasText: "Save"}).First()
	if err := save.Click(); err != nil {
		return err
	}

	return settle(page)
}

// changeSettings changes the theme's settings as "Settings for editors"
// says: the site before, the settings in the admin, and the site after.
func changeSettings(h *hand) error {
	if err := h.goTo(siteURL + "/"); err != nil {
		return err
	}

	h.pause(2500 * time.Millisecond)

	if err := h.goTo(siteURL + "/admin/theme"); err != nil {
		return err
	}

	if err := h.fill(h.page.GetByLabel("Accent colour"), "#2f6b3a"); err != nil {
		return err
	}

	if err := h.choose(h.page.GetByLabel("Headings"), "sans"); err != nil {
		return err
	}

	save := h.page.Locator(`form:has([name="value.accent"]) button[type=submit]`).Filter(playwright.LocatorFilterOptions{HasText: "Save"}).First()
	if err := h.clickOn(save); err != nil {
		return fmt.Errorf("saving the theme's settings: %w", err)
	}

	if err := h.goTo(siteURL + "/"); err != nil {
		return err
	}

	h.pause(3 * time.Second)

	headings, err := h.page.Locator("html").GetAttribute("data-headings")
	if err != nil {
		return err
	}

	return check(headings == "sans", "the site should have sans headings after the change, has %q", headings)
}

// setThemeSettings saves the bakery theme's accent and headings.
func setThemeSettings(page playwright.Page, accent, headings string) error {
	if _, err := page.Goto(siteURL + "/admin/theme"); err != nil {
		return err
	}

	if err := page.GetByLabel("Accent colour").Fill(accent); err != nil {
		return err
	}

	if err := selectOption(page.GetByLabel("Headings"), headings); err != nil {
		return err
	}

	save := page.Locator(`form:has([name="value.accent"]) button[type=submit]`).Filter(playwright.LocatorFilterOptions{HasText: "Save"}).First()
	if err := save.Click(); err != nil {
		return err
	}

	return settle(page)
}

// makeMistake makes the tutorial's mistake in the layout, takes the error
// page and puts the layout back.
func (t *run) makeMistake(visitor playwright.Page) error {
	m := regexp.MustCompile("In `([^`]+)`, change `([^`]+)` to `([^`]+)`").FindStringSubmatch(t.markdown)
	if m == nil {
		return fmt.Errorf("the tutorial no longer says which mistake to make")
	}

	file := filepath.Join(t.dir, m[1])

	source, err := os.ReadFile(file)
	if err != nil {
		return err
	}

	if n := strings.Count(string(source), m[2]); n != 1 {
		return fmt.Errorf("%s has %q %d times, want once", m[1], m[2], n)
	}

	if err := os.WriteFile(file, []byte(strings.Replace(string(source), m[2], m[3], 1)), 0o644); err != nil {
		return err
	}

	response, err := visitor.Goto(siteURL + "/")
	if err != nil {
		return err
	}

	if err := check(response.Status() == http.StatusInternalServerError, "the mistake should fail the page, status %d", response.Status()); err != nil {
		return err
	}

	if err := t.viewportScreenshot(visitor, "error.png"); err != nil {
		return err
	}

	if err := os.WriteFile(file, source, 0o644); err != nil {
		return err
	}

	log.Printf("%s: made the mistake in %s and put it back", t.slug, m[1])

	return expectText(visitor, siteURL+"/", "Fresh from the oven")
}

// writeFromTutorial writes file, relative to the site's folder, with the code
// block the tutorial gives for it: the block after "`file`" and a colon.
func (t *run) writeFromTutorial(file string) error {
	pattern := regexp.MustCompile("(?s)`" + regexp.QuoteMeta(file) + "`[^`\\n]*:\\n\\n```[a-z]*\\n(.*?)```")

	m := pattern.FindStringSubmatch(t.markdown)
	if m == nil {
		return fmt.Errorf("the tutorial gives no code block for %s", file)
	}

	path := filepath.Join(t.dir, file)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	log.Printf("%s: wrote %s", t.slug, file)

	return os.WriteFile(path, []byte(m[1]), 0o644)
}

// The bakery's logo: a loaf with three cuts on a round of the theme's
// accent, drawn here and saved as PNG, the image the tutorial offers.
const logoSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="256" height="256" viewBox="0 0 256 256">
<circle cx="128" cy="128" r="124" fill="#9a4a1f"/>
<circle cx="128" cy="128" r="106" fill="none" stroke="#fbf6ee" stroke-width="4" stroke-dasharray="1 11" stroke-linecap="round"/>
<path d="M50 152c0-46 38-72 78-72s78 26 78 72c0 15-11 24-27 24H77c-16 0-27-9-27-24z" fill="#f3dcb4"/>
<path d="M96 136l18-26M124 138l18-28M152 138l18-26" stroke="#c98a4b" stroke-width="9" stroke-linecap="round"/>
</svg>`

// logo draws the logo and saves it in the tutorial's images as name.
func (t *run) logo(b *browser, name string) (string, error) {
	page, err := b.page(nil)
	if err != nil {
		return "", err
	}

	if err := page.SetContent("<body style=\"margin:0\">" + logoSVG + "</body>"); err != nil {
		return "", err
	}

	path := filepath.Join(t.images, name)

	_, err = page.Locator("svg").Screenshot(playwright.LocatorScreenshotOptions{
		Path:           playwright.String(path),
		OmitBackground: playwright.Bool(true),
	})
	if err == nil {
		log.Printf("%s: wrote %s", t.slug, path)
	}

	return path, err
}
