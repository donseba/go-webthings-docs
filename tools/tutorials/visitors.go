package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"
)

// visitors follows the tutorial "Visitors and e-mail", on the site that the
// tutorial "Two languages" leaves.
func visitors(ctx context.Context, t *run) error {
	fifth, err := t.prerequisite("tutorial-languages")
	if err != nil {
		return err
	}
	defer fifth.stopServer()

	if err := languages(ctx, fifth); err != nil {
		return fmt.Errorf("following tutorial-languages first: %w", err)
	}

	t.dir = fifth.dir
	t.adopt(fifth)

	words := tutorialWords{markdown: t.markdown}

	titles := words.all("Enter the **Title**")
	intros := words.all("the **Introduction**")
	messages := words.all("the **Message**")
	name := words.after("enter the **Name**")
	email := words.after("the **E-mail**")
	success := words.after("the **Success message**")
	notify := words.after("the **Notification e-mail**")
	commentsNotify := words.after("the **Notification address**")
	reply := words.after("the **Reply**")
	subscriber := words.after("As a visitor, enter")
	subject := words.after("the **Subject**")
	guide := regexp.MustCompile(`Open (http://127\.0\.0\.1:8092/admin/site/guide/mail),`).FindStringSubmatch(t.markdown)
	testSubject := regexp.MustCompile(`the e-mail "([^"]+)" is there`).FindStringSubmatch(t.markdown)
	post := regexp.MustCompile(`open the post ([^.]+)\.`).FindStringSubmatch(t.markdown)

	for label, value := range map[string]string{"name": name, "e-mail address": email, "success message": success, "notification e-mail": notify, "comments' notification address": commentsNotify, "reply": reply, "subscriber": subscriber, "subject": subject} {
		if value == "" {
			return fmt.Errorf("the tutorial no longer names the %s", label)
		}
	}

	if err := check(len(titles) == 2 && len(intros) == 2 && len(messages) == 3, "want 2 titles, 2 introductions and 3 messages, found %d, %d and %d", len(titles), len(intros), len(messages)); err != nil {
		return err
	}

	if err := check(guide != nil && testSubject != nil && post != nil, "the tutorial no longer names the setup guide's e-mail step, the test e-mail or the post"); err != nil {
		return err
	}

	fields := ""
	warning := ""

	for _, block := range t.blocks("text") {
		switch {
		case strings.Contains(block, " | "):
			fields = block
		case strings.Contains(block, "WARN"):
			warning = strings.TrimSpace(block)
		}
	}

	if err := check(fields != "" && warning != "", "the tutorial no longer gives the form's fields or the start's warning"); err != nil {
		return err
	}

	shell := t.blocks("sh")
	if err := check(len(shell) == 4, "want 4 sh blocks (Mailpit, the start with Mailpit, the restart, the templates), found %d", len(shell)); err != nil {
		return err
	}

	// Mailpit, and the site sending to it.
	if err := t.shell(ctx, shell[0]); err != nil {
		return err
	}

	t.stopServer()

	if err := t.shell(ctx, shell[1]); err != nil {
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

	if err := h.goTo(guide[1]); err != nil {
		return err
	}

	if err := pageShows(admin, "SMTP 127.0.0.1:1025"); err != nil {
		return err
	}

	if err := h.click("Send a test e-mail to admin@example.test"); err != nil {
		return err
	}

	if _, err := waitForMail("admin@example.test", testSubject[1]); err != nil {
		return err
	}

	// The forms module in main.go, and a restart.
	code := t.blocks("go")
	if err := check(len(code) == 2, "want 2 go blocks (the import and the module), found %d", len(code)); err != nil {
		return err
	}

	if err := t.insertLineAfter("main.go", `/modules/events"`, code[0]); err != nil {
		return err
	}

	if err := t.insertLineAfter("main.go", `newsletter.Module(`, code[1]); err != nil {
		return err
	}

	t.stopServer()

	if err := t.shell(ctx, shell[2]); err != nil {
		return err
	}

	if err := check(strings.Contains(t.serverLog(), warning), "the start does not warn %q; it logs:\n%s", warning, t.serverLog()); err != nil {
		return err
	}

	// The form's templates.
	if err := t.shell(ctx, shell[3]); err != nil {
		return err
	}

	changes := regexp.MustCompile("In `([^`]+)`, change `([^`]+)` to `([^`]+)`").FindAllStringSubmatch(t.markdown, -1)
	if err := check(len(changes) == 1, "want 1 change of a template, found %d", len(changes)); err != nil {
		return err
	}

	if err := t.replaceInFile(changes[0][1], changes[0][2], changes[0][3]); err != nil {
		return err
	}

	if _, err := os.Stat(filepath.Join(t.dir, "templates/bakery/mail/contact/notify.gohtml")); err != nil {
		return fmt.Errorf("task templates did not write the e-mail's template: %w", err)
	}

	if err := makeForm(h, titles[0], intros[0], fields, success, notify); err != nil {
		return err
	}

	// The page of the setup guide, still a draft, shows the form.
	if err := h.goTo(siteURL + "/admin/pages"); err != nil {
		return err
	}

	if err := h.clickOn(admin.Locator("main a").Filter(playwright.LocatorFilterOptions{HasText: "Contact"}).First()); err != nil {
		return fmt.Errorf("the page Contact: %w", err)
	}

	if err := h.choose(admin.GetByLabel("Shows on this page"), "contact"); err != nil {
		return err
	}

	if err := publish(h); err != nil {
		return err
	}

	// A visitor writes.
	visitor, err := b.page(nil)
	if err != nil {
		return err
	}

	contact := siteURL + "/en/contact"

	if err := expectText(visitor, contact, titles[0]); err != nil {
		return err
	}

	if err := t.screenshot(visitor, contact, "contact.png"); err != nil {
		return err
	}

	// In main: the newsletter's box in the footer has an e-mail field too.
	for _, field := range []struct{ label, value string }{{"Name", name}, {"E-mail", email}, {"Message", messages[0]}} {
		if err := visitor.Locator("main").GetByLabel(field.label).Fill(field.value); err != nil {
			return fmt.Errorf("the contact form's %s: %w", field.label, err)
		}
	}

	if err := visitor.Locator("main button[type=submit]").Click(); err != nil {
		return err
	}

	if err := settle(visitor); err != nil {
		return err
	}

	if err := pageShows(visitor, success); err != nil {
		return err
	}

	notification, err := waitForMail(notify, titles[0])
	if err != nil {
		return err
	}

	if err := check(len(notification.ReplyTo) == 1 && notification.ReplyTo[0].Address == email, "the form's e-mail should be answered to %s, not %v", email, notification.ReplyTo); err != nil {
		return err
	}

	if err := expectText(admin, siteURL+"/admin/contact/inbox", name); err != nil {
		return err
	}

	// Comments below the news.
	if err := t.insertFromTutorial("templates/bakery/news/post.gohtml"); err != nil {
		return err
	}

	if err := h.goTo(siteURL + "/admin/comments/settings"); err != nil {
		return err
	}

	approval, err := admin.GetByLabel("Approve messages before they are shown").IsChecked()
	if err != nil {
		return err
	}

	if err := check(approval, "comments should wait for approval"); err != nil {
		return err
	}

	if err := h.fill(admin.GetByLabel("Notification address"), commentsNotify); err != nil {
		return err
	}

	if err := h.click("Save"); err != nil {
		return err
	}

	postURL := siteURL + "/en/news/" + slug(post[1])

	state := filepath.Join(t.work, "signed-in.json")
	if _, err := admin.Context().StorageState(playwright.BrowserContextStorageStateOptions{Path: playwright.String(state)}); err != nil {
		return err
	}

	if err := t.recordClip(b, state, "comment.webp", func(h *hand) error {
		return commentAndReply(h, postURL, name, messages[1], reply)
	}); err != nil {
		return err
	}

	if _, err := waitForMail(commentsNotify, "Comments: "+name); err != nil {
		return err
	}

	// The Dutch post has the same conversation.
	if _, err := visitor.Goto(postURL); err != nil {
		return err
	}

	dutch, err := visitor.Locator(`.languages a[hreflang=nl]`).GetAttribute("href")
	if err != nil {
		return err
	}

	if err := expectText(visitor, siteURL+dutch, reply); err != nil {
		return err
	}

	if err := pageShows(visitor, "Laat een reactie achter"); err != nil {
		return err
	}

	// The newsletter's texts, a subscriber and a mailing.
	if err := newsletterTexts(h, titles[1], intros[1]); err != nil {
		return err
	}

	if err := expectText(visitor, siteURL+"/en/", titles[1]); err != nil {
		return err
	}

	if err := visitor.Locator("#newsletter [name=email]").Fill(subscriber); err != nil {
		return err
	}

	if err := visitor.Locator("#newsletter button[type=submit]").Click(); err != nil {
		return err
	}

	if err := settle(visitor); err != nil {
		return err
	}

	if err := pageShows(visitor, "check your inbox"); err != nil {
		return err
	}

	confirmation, err := waitForMail(subscriber, "Please confirm your subscription")
	if err != nil {
		return err
	}

	mailpit, err := b.page(nil)
	if err != nil {
		return err
	}

	if err := t.topScreenshot(mailpit, mailpitURL+"/view/"+confirmation.ID, "confirmation.png", 430); err != nil {
		return err
	}

	link := regexp.MustCompile(`http://127\.0\.0\.1:8092/_/newsletter/confirm\?token=\w+`).FindString(confirmation.Text)
	if err := check(link != "", "the confirmation e-mail has no link to confirm:\n%s", confirmation.Text); err != nil {
		return err
	}

	if err := expectText(visitor, link, "Your subscription is confirmed"); err != nil {
		return err
	}

	if err := subscriberConfirmed(admin, subscriber); err != nil {
		return err
	}

	if err := sendMailing(h, subject, messages[2]); err != nil {
		return err
	}

	mailing, err := waitForMail(subscriber, subject)
	if err != nil {
		return err
	}

	if err := check(strings.Contains(mailing.Text, "/_/newsletter/unsubscribe?token="), "the mailing has no link to unsubscribe:\n%s", mailing.Text); err != nil {
		return err
	}

	if err := t.topScreenshot(mailpit, mailpitURL+"/view/"+mailing.ID, "mailing.png", 505); err != nil {
		return err
	}

	// Every e-mail of the tutorial, in Mailpit's inbox.
	if err := t.topScreenshot(mailpit, mailpitURL+"/", "inbox.png", 360); err != nil {
		return err
	}

	log.Printf("%s: Mailpit caught every e-mail", t.slug)

	return nil
}

// topScreenshot opens url and saves the top of the window, height pixels
// high, as name: Mailpit leaves the rest of the window empty.
func (t *run) topScreenshot(page playwright.Page, url, name string, height float64) error {
	if _, err := page.Goto(url); err != nil {
		return err
	}

	if err := settle(page); err != nil {
		return err
	}

	path := filepath.Join(t.images, name)
	clip := &playwright.Rect{Width: float64(viewport.Width), Height: height}

	_, err := page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(path), Clip: clip})
	if err == nil {
		log.Printf("%s: wrote %s", t.slug, path)
	}

	return err
}

// makeForm builds the contact form in the admin and publishes it.
func makeForm(h *hand, title, intro, fields, success, notify string) error {
	if err := h.goTo(siteURL + "/admin/contact"); err != nil {
		return err
	}

	if err := h.click("New form"); err != nil {
		return err
	}

	if err := h.fill(h.page.Locator("main [name=Title]"), title); err != nil {
		return err
	}

	if err := typeInEditor(h, 0, intro); err != nil {
		return err
	}

	if err := h.fill(h.page.Locator("main [name=Fields]"), strings.TrimRight(fields, "\n")); err != nil {
		return err
	}

	if err := typeInEditor(h, 1, success); err != nil {
		return err
	}

	if err := h.fill(h.page.Locator("main [name=Notify]"), notify); err != nil {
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

	return pageShows(h.page, "Unpublish")
}

// typeInEditor types text into the open page's Markdown editor number n,
// counting from 0.
func typeInEditor(h *hand, n int, text string) error {
	if err := h.clickOn(h.page.Locator("main .ProseMirror").Nth(n)); err != nil {
		return err
	}

	return h.typeText(text)
}

// commentAndReply writes a comment as a visitor, replies to it in the
// admin, and shows both below the post.
func commentAndReply(h *hand, post, name, message, reply string) error {
	if err := h.goTo(post); err != nil {
		return err
	}

	form := h.page.Locator(".wt-comment-form")

	if err := h.fill(form.GetByLabel("Name"), name); err != nil {
		return err
	}

	if err := h.clickOn(form.GetByLabel("Message")); err != nil {
		return err
	}

	if err := h.typeText(message); err != nil {
		return err
	}

	if err := h.clickOn(form.Locator("button[type=submit]")); err != nil {
		return err
	}

	if err := pageShows(h.page, "shown after approval"); err != nil {
		return err
	}

	h.pause(2 * time.Second)

	if err := h.goTo(siteURL + "/admin/comments"); err != nil {
		return err
	}

	if err := h.click("Reply"); err != nil {
		return err
	}

	if err := h.clickOn(h.page.Locator("main textarea")); err != nil {
		return err
	}

	if err := h.typeText(reply); err != nil {
		return err
	}

	if err := h.click("Send reply"); err != nil {
		return err
	}

	if err := h.goTo(post); err != nil {
		return err
	}

	comments := h.page.Locator(".wt-comments")
	if err := comments.ScrollIntoViewIfNeeded(); err != nil {
		return err
	}

	h.pause(3 * time.Second)

	for _, text := range []string{message, reply} {
		if err := pageShows(h.page, text); err != nil {
			return err
		}
	}

	return nil
}

// newsletterTexts writes and publishes the newsletter's English texts.
func newsletterTexts(h *hand, title, intro string) error {
	if err := h.goTo(siteURL + "/admin/newsletter"); err != nil {
		return err
	}

	if err := h.clickOn(h.page.Locator("main a").Filter(playwright.LocatorFilterOptions{HasText: "Texts"}).First()); err != nil {
		return err
	}

	if err := h.click("New texts"); err != nil {
		return err
	}

	if err := h.fill(h.page.Locator("main [name=Title]"), title); err != nil {
		return err
	}

	if err := typeInEditor(h, 0, intro); err != nil {
		return err
	}

	if err := h.click("Save"); err != nil {
		return err
	}

	if err := h.click("Publish"); err != nil {
		return err
	}

	return h.confirmIfAsked()
}

// subscriberConfirmed checks that the admin lists address as confirmed.
func subscriberConfirmed(admin playwright.Page, address string) error {
	if _, err := admin.Goto(siteURL + "/admin/newsletter"); err != nil {
		return err
	}

	row, err := admin.Locator("main tr").Filter(playwright.LocatorFilterOptions{HasText: address}).First().TextContent()
	if err != nil {
		return err
	}

	return check(strings.Contains(row, "Confirmed"), "the admin should list %s as confirmed: %s", address, strings.Join(strings.Fields(row), " "))
}

// sendMailing writes an English mailing and sends it to the subscribers.
func sendMailing(h *hand, subject, message string) error {
	if err := h.goTo(siteURL + "/admin/newsletter/mailings"); err != nil {
		return err
	}

	if err := h.click("New mailing"); err != nil {
		return err
	}

	if err := h.fill(h.page.Locator("main [name=Subject]"), subject); err != nil {
		return err
	}

	if err := h.choose(h.page.Locator("main [name=Language]"), "en"); err != nil {
		return err
	}

	if err := typeInEditor(h, 0, message); err != nil {
		return err
	}

	if err := h.click("Save"); err != nil {
		return err
	}

	if err := pageShows(h.page, "Confirmed subscribers who will receive this mailing: 1"); err != nil {
		return err
	}

	if err := h.click("Send to subscribers"); err != nil {
		return err
	}

	if err := h.confirmIfAsked(); err != nil {
		return err
	}

	return settle(h.page)
}

// insertLineAfter adds line to file below the only line that contains
// anchor, with that line's indentation.
func (t *run) insertLineAfter(file, anchor, line string) error {
	path := filepath.Join(t.dir, file)

	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	lines := strings.Split(string(source), "\n")
	at := -1

	for i, l := range lines {
		if strings.Contains(l, anchor) {
			if at != -1 {
				return fmt.Errorf("%s has %q more than once", file, anchor)
			}

			at = i
		}
	}

	if at == -1 {
		return fmt.Errorf("%s has no line with %q", file, anchor)
	}

	indent := lines[at][:len(lines[at])-len(strings.TrimLeft(lines[at], " \t"))]
	added := indent + strings.TrimSpace(line)

	lines = append(lines[:at+1], append([]string{added}, lines[at+1:]...)...)

	log.Printf("%s: added %s to %s", t.slug, strings.TrimSpace(line), file)

	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
}
