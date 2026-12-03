package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"
)

// agenda follows the tutorial "An agenda with sign-ups", on the site that
// the tutorial "Your own design" leaves.
func agenda(ctx context.Context, t *run) error {
	second, err := t.prerequisite("tutorial-own-design")
	if err != nil {
		return err
	}
	defer second.stopServer()

	if err := ownDesign(ctx, second); err != nil {
		return fmt.Errorf("following tutorial-own-design first: %w", err)
	}

	// The site still runs, in the bakery's theme.
	t.dir = second.dir
	t.adopt(second)

	words := tutorialWords{markdown: t.markdown}

	page := words.after("**New page**. Enter the title")
	event := words.after("**New event**. Enter the title")
	summary := words.after("As **Summary**, write")
	location := words.after("and as **Location**")
	places := words.after("set **Places** to")
	price := words.after("**Price per adult** to")
	email := words.after("an address such as")

	for name, value := range map[string]string{"page title": page, "event title": event, "summary": summary, "location": location, "places": places, "price": price, "e-mail address": email} {
		if value == "" {
			return fmt.Errorf("the tutorial no longer names the %s", name)
		}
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

	// A page for the workshops.
	if err := h.goTo(siteURL + "/admin/pages/new?locale=en"); err != nil {
		return err
	}

	if err := h.fill(admin.Locator("main [name=Title]"), page); err != nil {
		return err
	}

	if err := h.choose(admin.GetByLabel("Shows on this page"), "agenda"); err != nil {
		return err
	}

	if err := publish(h); err != nil {
		return err
	}

	// A workshop, on a Saturday a few weeks from now.
	start := saturdayAfter(time.Now().AddDate(0, 0, 21))

	if err := h.goTo(siteURL + "/admin/agenda/new?locale=en"); err != nil {
		return err
	}

	// By the fields' names: a required field's label has a marker after it.
	for _, field := range []struct{ name, value string }{
		{"Title", event},
		{"Start", start.Format("2006-01-02") + "T09:00"},
		{"End", start.Format("2006-01-02") + "T12:00"},
		{"Summary", summary},
		{"Location", location},
	} {
		if err := h.fill(admin.Locator("main [name="+field.name+"]"), field.value); err != nil {
			return fmt.Errorf("%s: %w", field.name, err)
		}
	}

	if err := publish(h); err != nil {
		return err
	}

	// Open the sign-ups.
	if err := h.goTo(siteURL + "/admin/signup"); err != nil {
		return err
	}

	if err := h.clickOn(admin.Locator("main a").Filter(playwright.LocatorFilterOptions{HasText: event}).First()); err != nil {
		return err
	}

	subject := admin.URL()

	// Not the navigation's "Site settings".
	if err := h.clickOn(admin.Locator("main a").Filter(playwright.LocatorFilterOptions{HasText: "Settings"}).First()); err != nil {
		return err
	}

	if err := h.tick(admin.Locator("main [name=Open]")); err != nil {
		return err
	}

	if err := h.fill(admin.Locator("main [name=Capacity]"), places); err != nil {
		return err
	}

	if err := h.fill(admin.Locator("main [name=AdultPrice]"), price); err != nil {
		return err
	}

	if err := h.clickOn(admin.Locator("form:has([name=Capacity]) button[type=submit]")); err != nil {
		return err
	}

	// The agenda in the bakery's theme.
	for _, file := range []string{
		"templates/bakery/agenda/list.gohtml",
		"templates/bakery/agenda/event.gohtml",
	} {
		if err := t.writeFromTutorial(file); err != nil {
			return err
		}
	}

	visitor, err := b.page(nil)
	if err != nil {
		return err
	}

	list := siteURL + "/en/" + strings.ToLower(page)
	if err := expectText(visitor, list, event); err != nil {
		return err
	}

	if err := t.screenshot(visitor, list, "agenda.png"); err != nil {
		return err
	}

	href, err := visitor.Locator("main a").Filter(playwright.LocatorFilterOptions{HasText: event}).First().GetAttribute("href")
	if err != nil {
		return err
	}

	eventURL := siteURL + href

	// Sign up as a visitor, on video: the page before, the form, the page
	// after.
	if err := t.recordClip(b, "", "signup.webp", func(h *hand) error {
		return signUp(h, eventURL, email)
	}); err != nil {
		return err
	}

	if err := check(strings.Contains(t.serverLog(), "mail not sent (no sender configured) to="+email), "the confirmation to %s is not in the log", email); err != nil {
		return err
	}

	capacity, err := strconv.Atoi(places)
	if err != nil {
		return err
	}

	if err := expectText(visitor, eventURL, fmt.Sprintf("%d of %d", capacity-1, capacity)); err != nil {
		return err
	}

	if err := t.elementScreenshot(visitor, eventURL, "main#content", "event.png"); err != nil {
		return err
	}

	// The sign-ups in the admin.
	if err := expectText(admin, subject, email); err != nil {
		return err
	}

	return t.screenshot(admin, subject, "signups.png")
}

// signUp signs up on the page of an event, as the tutorial's visitor does.
func signUp(h *hand, eventURL, email string) error {
	if err := h.goTo(eventURL); err != nil {
		return err
	}

	h.pause(2 * time.Second)

	if err := h.fill(h.page.Locator("#signup-name"), "Ada Baker"); err != nil {
		return err
	}

	if err := h.fill(h.page.Locator("#signup-email"), email); err != nil {
		return err
	}

	if err := h.click("Sign up"); err != nil {
		return err
	}

	h.pause(3 * time.Second)

	body, err := h.page.Locator("body").TextContent()
	if err != nil {
		return err
	}

	return check(strings.Contains(body, "you are registered"), "the page does not thank the visitor after signing up")
}

// publish saves the open editor as a draft and publishes it.
func publish(h *hand) error {
	if err := h.click("Save draft"); err != nil {
		return err
	}

	if err := h.click("Publish this revision"); err != nil {
		return err
	}

	return h.confirmIfAsked()
}

// saturdayAfter returns the first Saturday on or after day.
func saturdayAfter(day time.Time) time.Time {
	for day.Weekday() != time.Saturday {
		day = day.AddDate(0, 0, 1)
	}

	return day
}
