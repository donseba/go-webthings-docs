package main

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"
)

const (
	// onlineDomain is the domain the tutorial "Put it online" uses.
	onlineDomain = "bakery.example.com"
	// localDomain stands in for it: Caddy gives it a certificate of its own
	// CA, and Chromium finds it on this computer.
	localDomain = "bakery.test"
	localSite   = "https://" + localDomain
)

// online follows the tutorial "Put it online", on the site that the
// tutorial "A module of your own" leaves. A folder of the run stands in for
// the server: the commands for the server run there, without ssh and sudo,
// and Docker Compose starts the containers on this computer, with the
// domain bakery.test.
func online(ctx context.Context, t *run) error {
	seventh, err := t.prerequisite("tutorial-own-module")
	if err != nil {
		return err
	}
	defer seventh.stopServer()

	if err := ownModule(ctx, seventh); err != nil {
		return fmt.Errorf("following tutorial-own-module first: %w", err)
	}

	// The site on the computer is not needed online.
	seventh.stopServer()

	site := seventh.dir
	server := filepath.Join(t.work, "server")
	remote := filepath.Join(server, "corner-bakery")

	if err := os.MkdirAll(server, 0o755); err != nil {
		return err
	}

	t.dir = site

	for _, file := range []string{"Dockerfile", "compose.yaml", "Caddyfile"} {
		if err := t.writeFromTutorial(file); err != nil {
			return err
		}
	}

	shell := t.blocks("sh")
	if err := check(len(shell) == 11, "want 11 sh blocks, found %d", len(shell)); err != nil {
		return err
	}

	// Docker on the server: this computer has it.
	log.Printf("%s: skipped the installation of Docker on the server", t.slug)

	// Build and copy.
	if err := t.local(ctx, shell[1], site, server); err != nil {
		return err
	}

	if err := t.local(ctx, shell[2], site, server); err != nil {
		return err
	}

	// The settings, on the server.
	if err := t.onServer(ctx, shell[3], server); err != nil {
		return err
	}

	if err := t.serverSettings(remote); err != nil {
		return err
	}

	if err := t.onServer(ctx, shell[4], remote); err != nil {
		return err
	}

	// Start. Mailpit stands in for the mail provider.
	if err := t.startMailpit(ctx, "mailpit"); err != nil {
		return err
	}
	defer down(remote)

	if err := t.onServer(ctx, shell[5], remote); err != nil {
		return err
	}

	if err := t.onServer(ctx, shell[6], remote); err != nil {
		return err
	}

	setup, err := setupLink(remote)
	if err != nil {
		return err
	}

	b, err := newBrowser("--host-resolver-rules=MAP " + localDomain + " 127.0.0.1")
	if err != nil {
		return err
	}
	defer b.close()

	secure := &playwright.BrowserNewContextOptions{IgnoreHttpsErrors: playwright.Bool(true)}

	admin, err := b.page(secure)
	if err != nil {
		return err
	}

	email := "you@" + onlineDomain
	password := rand.Text()

	if err := firstAdministrator(t, admin, setup, email, password); err != nil {
		return err
	}

	if err := onlineSetUp(admin, email); err != nil {
		return err
	}

	visitor, err := b.page(&playwright.BrowserNewContextOptions{IgnoreHttpsErrors: playwright.Bool(true)})
	if err != nil {
		return err
	}

	if err := enforced(visitor, localSite+"/en/", localSite+"/en/news", localSite+"/en/contact"); err != nil {
		return err
	}

	// A backup from the admin, kept where the tutorial copies it to.
	backup := filepath.Join(remote, "backup.zip")

	if err := downloadBackup(t, admin, backup); err != nil {
		return err
	}

	// The nightly backup's commands.
	if err := t.onServer(ctx, shell[8], remote); err != nil {
		return err
	}

	for _, file := range []string{"backups/site.sqlite", "backups/media.tar.gz"} {
		if _, err := os.Stat(filepath.Join(remote, file)); err != nil {
			return fmt.Errorf("the nightly backup's commands made no %s: %w", file, err)
		}
	}

	// An update brings a change of the site online and keeps the settings
	// and the state.
	marker := "/* updated " + time.Now().Format(time.RFC3339Nano) + " */"

	stylesheet := filepath.Join(site, "templates/bakery/assets/site.css")
	if err := appendText(stylesheet, "\n"+marker+"\n"); err != nil {
		return err
	}

	if err := t.local(ctx, shell[7], site, server); err != nil {
		return err
	}

	if err := waitForSite(admin); err != nil {
		return err
	}

	if err := stylesheetHas(visitor, marker); err != nil {
		return fmt.Errorf("the update should bring the changed stylesheet online: %w", err)
	}

	if err := expectText(admin, localSite+"/admin/", "Dashboard"); err != nil {
		return fmt.Errorf("the account should survive an update: %w", err)
	}

	// The restore brings back what the backup holds: a tagline changed after
	// it returns to the one of the backup.
	tagline, err := changeTagline(admin, "Changed after the backup")
	if err != nil {
		return err
	}

	if err := expectText(visitor, localSite+"/en/", "Changed after the backup"); err != nil {
		return err
	}

	log.Printf("%s: skipped copying the backup to the server: the run saved it there", t.slug)

	if err := t.onServer(ctx, shell[10], remote); err != nil {
		return err
	}

	if err := waitForSite(visitor); err != nil {
		return err
	}

	if err := expectText(visitor, localSite+"/en/", tagline); err != nil {
		return fmt.Errorf("the restored site should have the backup's tagline: %w", err)
	}

	log.Printf("%s: the restore brought back the backup's content", t.slug)

	return nil
}

// local runs a block on this computer, in the site's folder, with the
// server's address replaced by the folder that stands in for it and the
// build for this computer's processor, so Docker runs it without emulation.
// A line "ssh <server> "…"" runs its command on the server, in its turn.
func (t *run) local(ctx context.Context, block, site, server string) error {
	var lines []string

	// flush runs the lines so far, on this computer.
	flush := func() error {
		if len(lines) == 0 {
			return nil
		}

		t.dir = site
		err := t.shell(ctx, strings.Join(lines, "\n"))
		lines = nil

		return err
	}

	for line := range strings.SplitSeq(strings.TrimSpace(block), "\n") {
		line = strings.TrimSpace(line)

		switch {
		case strings.HasPrefix(line, "ssh "+onlineDomain+" "):
			command, err := quoted(strings.TrimPrefix(line, "ssh "+onlineDomain+" "))
			if err != nil {
				return err
			}

			if err := flush(); err != nil {
				return err
			}

			if err := t.onServer(ctx, command, server); err != nil {
				return err
			}

			continue
		case strings.Contains(line, "GOARCH=amd64"):
			line = strings.Replace(line, "GOARCH=amd64", "GOARCH="+runtime.GOARCH, 1)
		case strings.Contains(line, onlineDomain+":"):
			line = strings.Replace(line, onlineDomain+":", server+"/", 1)
		}

		lines = append(lines, line)
	}

	return flush()
}

// onServer runs a block as on the server, starting in dir of the folder
// that stands in for it: without ssh, which signs in there, and without
// sudo, which Docker on this computer does not need.
func (t *run) onServer(ctx context.Context, block, dir string) error {
	t.dir = dir

	var lines []string

	for line := range strings.SplitSeq(strings.TrimSpace(block), "\n") {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "ssh ") || strings.HasPrefix(line, "sudo ") || line == "exit" {
			log.Printf("%s: skipped %s", t.slug, line)

			continue
		}

		lines = append(lines, line)
	}

	return t.shell(ctx, strings.Join(lines, "\n"))
}

// quoted returns the command between the double quotes of an ssh line.
func quoted(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return "", fmt.Errorf("want a command in double quotes after ssh, not %s", s)
	}

	return strings.ReplaceAll(s[1:len(s)-1], " && ", "\n"), nil
}

// serverSettings writes the tutorial's .env and the Caddyfile on the server
// for this computer: the stand-in domain, Caddy's own certificate, and
// Mailpit as the mail server, which takes mail without a password.
func (t *run) serverSettings(remote string) error {
	t.dir = remote

	if err := t.writeFromTutorial(".env"); err != nil {
		return err
	}

	env, err := os.ReadFile(filepath.Join(remote, ".env"))
	if err != nil {
		return err
	}

	var lines []string

	for line := range strings.SplitSeq(strings.TrimSpace(string(env)), "\n") {
		switch {
		case strings.HasPrefix(line, "WEBTHINGS_SMTP_USERNAME="), strings.HasPrefix(line, "WEBTHINGS_SMTP_PASSWORD="):
			continue
		case strings.HasPrefix(line, "WEBTHINGS_SMTP_HOST="):
			lines = append(lines, "WEBTHINGS_SMTP_HOST=host.docker.internal", "WEBTHINGS_SMTP_PORT=1025")

			continue
		}

		lines = append(lines, strings.ReplaceAll(line, onlineDomain, localDomain))
	}

	if err := os.WriteFile(filepath.Join(remote, ".env"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return err
	}

	caddyfile := filepath.Join(remote, "Caddyfile")

	source, err := os.ReadFile(caddyfile)
	if err != nil {
		return err
	}

	changed := strings.Replace(string(source), onlineDomain+" {\n", localDomain+" {\n    tls internal\n", 1)
	if changed == string(source) {
		return fmt.Errorf("the Caddyfile does not start with %s {", onlineDomain)
	}

	log.Printf("%s: .env and Caddyfile for %s, with Mailpit as the mail server", t.slug, localDomain)

	return os.WriteFile(caddyfile, []byte(changed), 0o644)
}

// setupLink waits for the site's first start and returns the link to create
// the first administrator from its log, on the stand-in domain.
func setupLink(remote string) (string, error) {
	link := regexp.MustCompile(`no account exists yet: open this link to create the first administrator account setup="([^"]+)"`)

	for range 60 {
		cmd := exec.Command("docker", "compose", "logs", "site")
		cmd.Dir = remote

		output, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("docker compose logs: %w\n%s", err, output)
		}

		if m := link.FindStringSubmatch(string(output)); m != nil {
			if !strings.HasPrefix(m[1], localSite+"/") {
				return "", fmt.Errorf("the setup link should be on the site's address, %s, not %s", localSite, m[1])
			}

			return m[1], nil
		}

		time.Sleep(time.Second)
	}

	return "", fmt.Errorf("the site's log has no link to create the first administrator")
}

// firstAdministrator opens the setup link and creates the account.
func firstAdministrator(t *run, page playwright.Page, setup, email, password string) error {
	if err := waitForSite(page); err != nil {
		return err
	}

	if _, err := page.Goto(setup); err != nil {
		return err
	}

	for _, field := range []struct{ name, value string }{
		{"Email", email},
		{"Name", "Alex Baker"},
		{"Password", password},
		{"Repeat", password},
	} {
		if err := page.Locator("main [name=" + field.name + "]").Fill(field.value); err != nil {
			return fmt.Errorf("the setup form's %s: %w", field.name, err)
		}
	}

	if err := t.viewportScreenshot(page, "setup.png"); err != nil {
		return err
	}

	return click(page, "Create account")
}

// onlineSetUp follows the setup guide online: the bakery's theme, the test
// e-mail that arrives, and an enforced Content-Security-Policy.
func onlineSetUp(page playwright.Page, email string) error {
	// Creating the account leads to the guide's first page.
	steps := []func() error{
		func() error { return click(page, "Start") },

		// 1. Site.
		func() error { return selectOption(page.GetByLabel("Timezone"), "Europe/Amsterdam") },
		func() error { return click(page, "Save languages") },
		func() error { return page.GetByLabel("Site title").Fill("Corner Bakery") },
		func() error { return page.GetByLabel("Tagline").Fill("Fresh bread from the neighbourhood since 1952") },
		func() error { return click(page, "Save and continue") },

		// 2. Theme: the bakery's own.
		func() error {
			return page.Locator(`form:has(input[name=theme][value="bakery"]) button`).First().Click()
		},
		func() error { return click(page, "Confirm") },
		func() error { return click(page, "Save and continue") },

		// 3. E-mail, which now arrives.
		func() error { return click(page, "Send a test e-mail") },
		func() error {
			_, err := waitForMail(email, "Test e-mail from Corner Bakery")

			return err
		},
		func() error { return click(page, "Next step") },

		// 4. Pages.
		func() error { return tickOnly(page, "module-news", "page-about", "page-contact") },
		func() error { return click(page, "Create the ticked pages") },
		func() error { return click(page, "Next step") },

		// 5. Security, enforced.
		func() error { return selectOption(page.GetByLabel("Content-Security-Policy"), "enforce") },
		func() error { return click(page, "Save and continue") },
		func() error { return click(page, "Finish setup") },
	}

	for i, step := range steps {
		if err := step(); err != nil {
			return fmt.Errorf("setup guide online, step %d of %d: %w", i+1, len(steps), err)
		}
	}

	return expectText(page, localSite+"/en/", "Fresh bread from the neighbourhood since 1952")
}

// enforced opens pages and checks that the browser blocked nothing under
// the enforced Content-Security-Policy.
func enforced(page playwright.Page, urls ...string) error {
	var blocked []string

	page.OnConsole(func(message playwright.ConsoleMessage) {
		if strings.Contains(message.Text(), "Content Security Policy") {
			blocked = append(blocked, message.Text())
		}
	})

	for _, url := range urls {
		if _, err := page.Goto(url); err != nil {
			return err
		}

		if err := settle(page); err != nil {
			return err
		}
	}

	return check(len(blocked) == 0, "the enforced Content-Security-Policy blocked: %s", strings.Join(blocked, "; "))
}

// downloadBackup downloads a backup under Backup and saves it as path.
func downloadBackup(t *run, page playwright.Page, path string) error {
	if _, err := page.Goto(localSite + "/admin/backup"); err != nil {
		return err
	}

	if err := t.viewportScreenshot(page, "backup.png"); err != nil {
		return err
	}

	download, err := page.ExpectDownload(func() error {
		return named(page, "Download backup").Click()
	})
	if err != nil {
		return err
	}

	if err := download.SaveAs(path); err != nil {
		return err
	}

	archive, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("the backup does not open: %w", err)
	}
	defer func() {
		_ = archive.Close()
	}()

	found := map[string]bool{}

	for _, file := range archive.File {
		found[file.Name] = true
	}

	log.Printf("%s: downloaded %s (%d files)", t.slug, download.SuggestedFilename(), len(archive.File))

	return check(found["site.sqlite"] && found["manifest.json"], "the backup should hold site.sqlite and manifest.json")
}

// changeTagline sets the English tagline under Site settings and returns
// the one before.
func changeTagline(page playwright.Page, tagline string) (string, error) {
	if _, err := page.Goto(localSite + "/admin/site"); err != nil {
		return "", err
	}

	texts := page.Locator("form[action*='/site/text']")

	before, err := texts.Locator("[name=Tagline]").InputValue()
	if err != nil {
		return "", err
	}

	if err := texts.Locator("[name=Tagline]").Fill(tagline); err != nil {
		return "", err
	}

	if err := texts.Locator("button[type=submit]").Click(); err != nil {
		return "", err
	}

	return before, settle(page)
}

// appendText adds text to the end of file.
func appendText(file, text string) error {
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}

	if _, err := f.WriteString(text); err != nil {
		_ = f.Close()

		return err
	}

	return f.Close()
}

// stylesheetHas checks that the home page's stylesheet of the theme, site.css,
// holds text.
func stylesheetHas(page playwright.Page, text string) error {
	if _, err := page.Goto(localSite + "/en/"); err != nil {
		return err
	}

	href, err := page.Locator(`link[rel=stylesheet][href*="site"]`).First().GetAttribute("href")
	if err != nil {
		return err
	}

	response, err := page.Goto(localSite + href)
	if err != nil {
		return err
	}

	body, err := response.Text()
	if err != nil {
		return err
	}

	return check(strings.Contains(body, text), "%s does not hold %q", href, text)
}

// waitForSite waits until the site answers through Caddy, as after a start.
func waitForSite(page playwright.Page) error {
	var last error

	for range 60 {
		response, err := page.Goto(localSite + "/en/")
		if err == nil && response.Status() == 200 {
			return nil
		}

		last = err
		if err == nil {
			last = fmt.Errorf("status %d", response.Status())
		}

		time.Sleep(time.Second)
	}

	return fmt.Errorf("the site does not answer at %s: %w", localSite, last)
}

// down removes what Docker Compose started on the server: the containers,
// Caddy's volumes and the site's image.
func down(remote string) {
	cmd := exec.Command("docker", "compose", "down", "--volumes", "--rmi", "local")
	cmd.Dir = remote

	if output, err := cmd.CombinedOutput(); err != nil {
		log.Printf("docker compose down: %v\n%s", err, output)
	}
}
