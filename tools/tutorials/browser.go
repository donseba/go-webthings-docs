package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"
)

// The size of the screenshots and clips: a laptop's browser window.
var viewport = playwright.Size{Width: 1200, Height: 760}

// browser is Playwright's Chromium with one context, signed in once the
// tutorial has signed in.
type browser struct {
	pw      *playwright.Playwright
	browser playwright.Browser
	context playwright.BrowserContext
}

// newBrowser starts Chromium with args on its command line, such as a host
// resolver rule.
func newBrowser(args ...string) (*browser, error) {
	if err := playwright.Install(&playwright.RunOptions{Browsers: []string{"chromium"}, Verbose: false}); err != nil {
		return nil, fmt.Errorf("installing Playwright's Chromium: %w", err)
	}

	pw, err := playwright.Run()
	if err != nil {
		return nil, err
	}

	chromium, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{Args: args})
	if err != nil {
		return nil, err
	}

	return &browser{pw: pw, browser: chromium}, nil
}

// page opens a page in a new context. With state, the context starts with
// that saved session; with video, it records into that folder.
func (b *browser) page(options *playwright.BrowserNewContextOptions) (playwright.Page, error) {
	if options == nil {
		options = &playwright.BrowserNewContextOptions{}
	}

	options.Viewport = &viewport
	options.ColorScheme = playwright.ColorSchemeLight
	options.Locale = playwright.String("en-GB")

	context, err := b.browser.NewContext(*options)
	if err != nil {
		return nil, err
	}

	context.SetDefaultTimeout(30_000)

	if b.context == nil {
		b.context = context
	}

	return context.NewPage()
}

func (b *browser) close() {
	_ = b.browser.Close()
	_ = b.pw.Stop()
}

// click clicks the button or link named name on the page, such as "Save
// draft", and waits until what it started is done. A confirmation the admin
// asks for afterwards is left to the next click ("Confirm").
func click(page playwright.Page, name string) error {
	if err := named(page, name).Click(); err != nil {
		return fmt.Errorf("%q: %w", name, err)
	}

	return settle(page)
}

// named is the first visible button or link with name in its text.
func named(page playwright.Page, name string) playwright.Locator {
	return page.Locator(":is(button, a):visible").
		Filter(playwright.LocatorFilterOptions{HasText: name}).
		First()
}

// settle waits for the page to load and its requests to end, such as an
// htmx swap after a click.
func settle(page playwright.Page) error {
	// What a click starts begins a moment after it.
	time.Sleep(200 * time.Millisecond)

	err := page.WaitForLoadState(playwright.PageWaitForLoadStateOptions{State: playwright.LoadStateNetworkidle})
	if err != nil {
		return err
	}

	// htmx settles its swap after the last request.
	time.Sleep(150 * time.Millisecond)

	return nil
}

func selectOption(field playwright.Locator, value string) error {
	_, err := field.SelectOption(playwright.SelectOptionValues{Values: &[]string{value}})

	return err
}

// expectText opens url and checks that the page shows text.
func expectText(page playwright.Page, url, text string) error {
	if _, err := page.Goto(url); err != nil {
		return err
	}

	// The text as written, not as CSS shows it, such as in capitals.
	body, err := page.Locator("body").TextContent()
	if err != nil {
		return err
	}

	shown := strings.Join(strings.Fields(body), " ")
	if len(shown) > 400 {
		shown = shown[:400] + "…"
	}

	return check(strings.Contains(body, text), "%s does not show %q; it shows: %s", url, text, shown)
}

// screenshot opens url and saves what the window shows as name.
func (t *run) screenshot(page playwright.Page, url, name string) error {
	if _, err := page.Goto(url); err != nil {
		return err
	}

	if err := settle(page); err != nil {
		return err
	}

	return t.viewportScreenshot(page, name)
}

func (t *run) viewportScreenshot(page playwright.Page, name string) error {
	path := filepath.Join(t.images, name)

	_, err := page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(path)})
	if err == nil {
		log.Printf("%s: wrote %s", t.slug, path)
	}

	return err
}

// elementScreenshot opens url and saves the first element matching selector
// as name.
func (t *run) elementScreenshot(page playwright.Page, url, selector, name string) error {
	if _, err := page.Goto(url); err != nil {
		return err
	}

	path := filepath.Join(t.images, name)

	_, err := page.Locator(selector).First().Screenshot(playwright.LocatorScreenshotOptions{Path: playwright.String(path)})
	if err == nil {
		log.Printf("%s: wrote %s", t.slug, path)
	}

	return err
}

// recordClip records steps in a new context with the session in state, or
// as a visitor without one when state is empty, and
// saves the video as an animated WebP image, name, which every browser and
// GitHub show without a player. The steps get a hand that shows what it does
// (see hand); in a quick run they run without a recording, at once.
func (t *run) recordClip(b *browser, state, name string, steps func(*hand) error) error {
	var session *string
	if state != "" {
		session = playwright.String(state)
	}

	if t.quick {
		page, err := b.page(&playwright.BrowserNewContextOptions{StorageStatePath: session})
		if err != nil {
			return err
		}

		h, err := newHand(page, false)
		if err != nil {
			return err
		}

		return steps(h)
	}

	videos := filepath.Join(t.work, "videos")

	page, err := b.page(&playwright.BrowserNewContextOptions{
		StorageStatePath: session,
		RecordVideo:      &playwright.RecordVideo{Dir: playwright.String(videos), Size: &viewport},
		// The drawn cursor is a style and a script of the recording's own.
		BypassCSP: playwright.Bool(true),
	})
	if err != nil {
		return err
	}

	if err := page.Context().AddInitScript(playwright.Script{Content: playwright.String(cursorScript)}); err != nil {
		return err
	}

	h, err := newHand(page, true)
	if err != nil {
		return err
	}

	if err := steps(h); err != nil {
		return err
	}

	if err := page.Context().Close(); err != nil {
		return err
	}

	video, err := page.Video().Path()
	if err != nil {
		return err
	}

	return t.animatedWebP(video, name)
}

// animatedWebP turns a video into an animated WebP, 900 pixels wide at ten
// frames a second: ffmpeg writes a GIF with a palette of its own, gif2webp
// compresses it.
func (t *run) animatedWebP(video, name string) error {
	gif := filepath.Join(t.work, strings.TrimSuffix(name, filepath.Ext(name))+".gif")
	path := filepath.Join(t.images, name)

	filter := "fps=10,scale=900:-1:flags=lanczos,split[a][b];[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=bayer:bayer_scale=4"

	// A clip of a small page keeps only the top of the window.
	if t.clipHeight > 0 {
		filter = fmt.Sprintf("crop=iw:%d:0:0,", t.clipHeight) + filter
	}

	commands := [][]string{
		{"ffmpeg", "-y", "-loglevel", "error", "-i", video, "-vf", filter, "-loop", "0", gif},
		{"gif2webp", "-quiet", "-lossy", "-q", "70", "-m", "6", "-mixed", gif, "-o", path},
	}

	for _, args := range commands {
		output, err := exec.Command(args[0], args[1:]...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s: %w\n%s", args[0], err, output)
		}
	}

	info, err := os.Stat(path)
	if err != nil {
		return err
	}

	log.Printf("%s: wrote %s (%d kB)", t.slug, path, info.Size()/1024)

	return nil
}
