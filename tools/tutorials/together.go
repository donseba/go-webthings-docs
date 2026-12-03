package main

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"
)

// together follows the tutorial "Working together", on the site that the
// tutorial "An agenda with sign-ups" leaves.
func together(ctx context.Context, t *run) error {
	third, err := t.prerequisite("tutorial-agenda")
	if err != nil {
		return err
	}
	defer third.stopServer()

	if err := agenda(ctx, third); err != nil {
		return fmt.Errorf("following tutorial-agenda first: %w", err)
	}

	t.dir = third.dir
	t.adopt(third)

	words := tutorialWords{markdown: t.markdown}

	group := words.after("enter the **Group name**")
	email := words.after("enter the **Email**")
	name := words.after("the **Name**")
	password := words.after("12 characters, such as")
	event := words.after("**New event** and enter the title")
	summary := words.after("As **Summary**, write")
	reason := words.after("As **Reason for rejection**, write")
	changed := words.after("Change the **Summary** to")

	for label, value := range map[string]string{"group": group, "e-mail address": email, "name": name, "password": password, "event title": event, "summary": summary, "reason": reason, "changed summary": changed} {
		if value == "" {
			return fmt.Errorf("the tutorial no longer names the %s", label)
		}
	}

	// The page of the workshops, from the tutorial before.
	workshops := siteURL + "/en/" + strings.ToLower(tutorialWords{markdown: third.markdown}.after("**New page**. Enter the title"))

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

	if err := makeGroup(t, h, group); err != nil {
		return err
	}

	if err := makeAccount(h, email, name, password, group); err != nil {
		return err
	}

	// Ask for a review in the agenda.
	if err := h.goTo(siteURL + "/admin/site"); err != nil {
		return err
	}

	exact := playwright.LocatorGetByLabelOptions{Exact: playwright.Bool(true)}

	if err := h.tick(admin.Locator("#review").GetByLabel("Agenda", exact)); err != nil {
		return err
	}

	if err := h.clickOn(admin.Locator("#review button[type=submit]")); err != nil {
		return err
	}

	// Sam, in a window of their own.
	sam, err := b.page(nil)
	if err != nil {
		return err
	}

	if err := signInAs(sam, email, password); err != nil {
		return err
	}

	// What Sam's admin has, to look at with -keep.
	if _, err := sam.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(t.work, "sam-dashboard.png"))}); err != nil {
		return err
	}

	if err := refused(sam, "/admin/pages", "/admin/signup"); err != nil {
		return err
	}

	s, err := newHand(sam, false)
	if err != nil {
		return err
	}

	// A workshop two weeks after the sourdough one.
	start := saturdayAfter(time.Now().AddDate(0, 0, 21)).AddDate(0, 0, 14)

	if err := s.goTo(siteURL + "/admin/agenda/new?locale=en"); err != nil {
		return err
	}

	for _, field := range []struct{ name, value string }{
		{"Title", event},
		{"Start", start.Format("2006-01-02") + "T09:00"},
		{"End", start.Format("2006-01-02") + "T13:00"},
		{"Summary", summary},
	} {
		if err := s.fill(sam.Locator("main [name="+field.name+"]"), field.value); err != nil {
			return fmt.Errorf("%s: %w", field.name, err)
		}
	}

	if err := s.click("Save draft"); err != nil {
		return err
	}

	publish, err := named(sam, "Publish this revision").Count()
	if err != nil {
		return err
	}

	if err := check(publish == 0, "Sam should not see Publish this revision"); err != nil {
		return err
	}

	if err := pageShows(sam, "can be published once a reviewer approves it"); err != nil {
		return err
	}

	if err := s.click("Submit for review"); err != nil {
		return err
	}

	if err := pageShows(sam, "In review"); err != nil {
		return err
	}

	if err := t.screenshot(sam, sam.URL(), "submitted.png"); err != nil {
		return err
	}

	// The reviewers' e-mail goes out in the background.
	mailed := "mail not sent (no sender configured) to=" + starterEmail + ` subject="Waiting for your review: ` + event + `"`
	if err := waitForLog(t, mailed); err != nil {
		return err
	}

	// Send it back.
	if err := t.screenshot(admin, siteURL+"/admin/", "attention.png"); err != nil {
		return err
	}

	if err := openForReview(h, event); err != nil {
		return err
	}

	// By the form: the reason's label points to the approval's note, which
	// has the same id.
	if err := h.fill(admin.Locator("form[action*='/reject'] textarea"), reason); err != nil {
		return err
	}

	if err := h.click("Reject"); err != nil {
		return err
	}

	if err := h.confirmIfAsked(); err != nil {
		return err
	}

	// Sam changes it and submits it again.
	if err := s.goTo(siteURL + "/admin/agenda"); err != nil {
		return err
	}

	if err := s.clickOn(sam.Locator("main a").Filter(playwright.LocatorFilterOptions{HasText: event}).First()); err != nil {
		return err
	}

	for _, text := range []string{"Rejected", reason} {
		if err := pageShows(sam, text); err != nil {
			return err
		}
	}

	if err := s.fill(sam.Locator("main [name=Summary]"), changed); err != nil {
		return err
	}

	if err := s.click("Save draft"); err != nil {
		return err
	}

	if err := s.click("Submit for review"); err != nil {
		return err
	}

	// Approve and publish, on video: the workshops before, the review, the
	// workshops after.
	state := filepath.Join(t.work, "signed-in.json")
	if _, err := admin.Context().StorageState(playwright.BrowserContextStorageStateOptions{Path: playwright.String(state)}); err != nil {
		return err
	}

	if err := t.recordClip(b, state, "approve.webp", func(h *hand) error {
		return approve(h, workshops, event)
	}); err != nil {
		return err
	}

	visitor, err := b.page(nil)
	if err != nil {
		return err
	}

	return expectText(visitor, workshops, changed)
}

// makeGroup adds the group name, which may read, create and edit in the
// agenda.
func makeGroup(t *run, h *hand, name string) error {
	if err := h.goTo(siteURL + "/admin/groups"); err != nil {
		return err
	}

	if err := h.fill(h.page.GetByLabel("Group name"), name); err != nil {
		return err
	}

	if err := h.click("Add group"); err != nil {
		return err
	}

	exact := playwright.PageGetByLabelOptions{Exact: playwright.Bool(true)}

	for _, right := range []string{"Agenda: Create", "Agenda: Edit"} {
		if err := h.tick(h.page.GetByLabel(right, exact)); err != nil {
			return fmt.Errorf("%s: %w", right, err)
		}
	}

	if err := h.clickOn(h.page.Locator("main form:has([data-rights-matrix]) button[type=submit]")); err != nil {
		return err
	}

	// Read comes with them.
	if err := h.goTo(h.page.URL()); err != nil {
		return err
	}

	for _, right := range []string{"Agenda: Read", "Agenda: Create", "Agenda: Edit"} {
		ticked, err := h.page.GetByLabel(right, exact).IsChecked()
		if err != nil {
			return err
		}

		if err := check(ticked, "%s should be ticked after saving", right); err != nil {
			return err
		}
	}

	for _, right := range []string{"Agenda: Publish", "Agenda: Review"} {
		ticked, err := h.page.GetByLabel(right, exact).IsChecked()
		if err != nil {
			return err
		}

		if err := check(!ticked, "%s should not be ticked", right); err != nil {
			return err
		}
	}

	return t.elementScreenshot(h.page, h.page.URL(), "main .surface", "group.png")
}

// makeAccount adds an editor and puts them in group.
func makeAccount(h *hand, email, name, password, group string) error {
	if err := h.goTo(siteURL + "/admin/accounts"); err != nil {
		return err
	}

	for _, field := range []struct{ name, value string }{
		{"Email", email},
		{"Name", name},
		{"Password", password},
	} {
		if err := h.fill(h.page.Locator("main [name="+field.name+"]"), field.value); err != nil {
			return fmt.Errorf("%s: %w", field.name, err)
		}
	}

	role, err := h.page.Locator("main [name=Role] option:checked").TextContent()
	if err != nil {
		return err
	}

	if err := check(strings.HasPrefix(strings.TrimSpace(role), "Editor"), "a new account should be an editor, not %q", role); err != nil {
		return err
	}

	if err := h.click("Create account"); err != nil {
		return err
	}

	if err := h.clickOn(h.page.Locator("main a.select-row").Filter(playwright.LocatorFilterOptions{HasText: email}).First()); err != nil {
		return err
	}

	if err := h.tick(h.page.Locator("main").GetByLabel(group, playwright.LocatorGetByLabelOptions{Exact: playwright.Bool(true)})); err != nil {
		return err
	}

	return h.click("Save groups")
}

// openForReview opens the revision of event that the dashboard lists under
// "Needs attention".
func openForReview(h *hand, event string) error {
	if err := h.goTo(siteURL + "/admin/"); err != nil {
		return err
	}

	waiting := h.page.Locator("#dashboard-attention a").Filter(playwright.LocatorFilterOptions{HasText: event}).First()
	if err := h.clickOn(waiting); err != nil {
		return fmt.Errorf("%s under Needs attention: %w", event, err)
	}

	return pageShows(h.page, "Review this revision")
}

// approve approves and publishes event, as "Approve and publish" says: the
// workshops before, the review, the workshops after.
func approve(h *hand, workshops, event string) error {
	if err := h.goTo(workshops); err != nil {
		return err
	}

	body, err := h.page.Locator("body").TextContent()
	if err != nil {
		return err
	}

	if err := check(!strings.Contains(body, event), "%s should not be on the site before it is approved", event); err != nil {
		return err
	}

	h.pause(2 * time.Second)

	if err := openForReview(h, event); err != nil {
		return err
	}

	if err := h.tick(h.page.GetByLabel("Publish this revision now")); err != nil {
		return err
	}

	if err := h.click("Approve"); err != nil {
		return err
	}

	if err := h.confirmIfAsked(); err != nil {
		return err
	}

	if err := h.goTo(workshops); err != nil {
		return err
	}

	h.pause(3 * time.Second)

	return pageShows(h.page, event)
}

// refused checks that the signed-in account may not open the admin's paths.
func refused(page playwright.Page, paths ...string) error {
	for _, path := range paths {
		response, err := page.Goto(siteURL + path)
		if err != nil {
			return err
		}

		if err := check(response.Status() == http.StatusForbidden, "%s should be refused, status %d", path, response.Status()); err != nil {
			return err
		}
	}

	return nil
}

// pageShows checks that the open page shows text.
func pageShows(page playwright.Page, text string) error {
	body, err := page.Locator("body").TextContent()
	if err != nil {
		return err
	}

	return check(strings.Contains(body, text), "%s does not show %q", page.URL(), text)
}

// waitForLog waits a few seconds for text in the site's log.
func waitForLog(t *run, text string) error {
	for range 20 {
		if strings.Contains(t.serverLog(), text) {
			return nil
		}

		time.Sleep(250 * time.Millisecond)
	}

	return fmt.Errorf("the log does not have %s", text)
}
