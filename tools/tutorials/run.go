package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

// run is the state of one tutorial being followed.
type run struct {
	slug     string
	markdown string
	// work is the empty folder the tutorial starts in, dir the folder its
	// commands run in now: a "cd" in a ```sh block moves it.
	work, dir string
	// images is where the tutorial's images go.
	images string
	// starter is a starter checkout to copy instead of running gonew; empty
	// runs the tutorial's gonew line, which gets the released starter.
	starter string
	// core is a go-webthings checkout that the site uses instead of the
	// released version; empty uses the version the starter requires.
	core string
	// docs is the docs/ folder the tutorials come from.
	docs string
	// quick follows a tutorial without making its images, as the start of a
	// tutorial that builds on it.
	quick bool

	server *exec.Cmd
	// stopped receives the server's end.
	stopped chan error
	log     *syncBuffer

	// mailpit catches the site's mail, once a tutorial starts it.
	mailpit *exec.Cmd
	// env holds the variables the tutorial exported, as NAME=value.
	env []string
	// clipHeight, when set, keeps only the top of the window in clips, in
	// pixels of the recording.
	clipHeight int
}

var fence = regexp.MustCompile("(?ms)^```([a-z]*)\\n(.*?)^```")

// blocks returns the code blocks of the tutorial in a language, such as "sh",
// in order.
func (t *run) blocks(lang string) []string {
	var found []string

	for _, m := range fence.FindAllStringSubmatch(t.markdown, -1) {
		if m[1] == lang {
			found = append(found, m[2])
		}
	}

	return found
}

// shell runs a ```sh block line by line, as a reader types it: "cd" moves to
// another folder, "export" sets a variable for the lines after it, a line
// ending in "task dev" starts the site in the background, "go run ." the
// app of the tutorial without a site, "mailpit" starts Mailpit in the
// background, and every other line must succeed.
func (t *run) shell(ctx context.Context, block string) error {
	for line := range strings.SplitSeq(strings.TrimSpace(block), "\n") {
		line = strings.TrimSpace(line)

		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, "cd "):
			t.dir = filepath.Join(t.dir, strings.TrimSpace(strings.TrimPrefix(line, "cd ")))
			log.Printf("%s: $ %s", t.slug, line)
		case strings.HasSuffix(line, "task dev"):
			if err := t.startServer(ctx, line); err != nil {
				return err
			}
		case line == "go run .":
			if err := t.startServerAt(ctx, line, appURL); err != nil {
				return err
			}
		case line == "mailpit":
			if err := t.startMailpit(ctx, line); err != nil {
				return err
			}
		case strings.HasPrefix(line, "export "):
			if err := t.export(line); err != nil {
				return err
			}
		case strings.Contains(line, "gonew"):
			if err := t.newSite(ctx, line); err != nil {
				return err
			}
		default:
			if err := t.runLine(ctx, line); err != nil {
				return err
			}
		}
	}

	return nil
}

// runLine runs one line in the folder the tutorial is in, as a reader's
// terminal does, and fails when the line fails.
func (t *run) runLine(ctx context.Context, line string) error {
	log.Printf("%s: $ %s", t.slug, line)

	cmd := exec.CommandContext(ctx, "sh", "-c", line)
	cmd.Dir = t.dir
	cmd.Env = t.readerEnv()

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w\n%s", line, err, output)
	}

	return nil
}

// newSite does what a gonew line does: it runs the line, or copies the
// starter checkout of -starter instead, and with -core points the new site
// at the go-webthings checkout.
func (t *run) newSite(ctx context.Context, line string) error {
	if t.starter != "" {
		if err := t.copyStarter(line); err != nil {
			return err
		}
	} else if err := t.runLine(ctx, line); err != nil {
		return err
	}

	if t.core == "" {
		return nil
	}

	return t.useCore(ctx, line)
}

// readerEnv is the environment of a reader's terminal: no Go workspace, so
// the site gets the released go-webthings as a reader's does, and the
// variables the tutorial exported so far.
func (t *run) readerEnv() []string {
	return append(append(os.Environ(), "GOWORK=off"), t.env...)
}

// export keeps the variable of an "export NAME=value" line for the commands
// after it, as the reader's terminal does. The value may be quoted.
func (t *run) export(line string) error {
	name, value, ok := strings.Cut(strings.TrimSpace(strings.TrimPrefix(line, "export ")), "=")
	if !ok || name == "" {
		return fmt.Errorf("%s: want export NAME=value", line)
	}

	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		value = value[1 : len(value)-1]
	}

	log.Printf("%s: $ %s", t.slug, line)

	t.env = append(t.env, name+"="+value)

	return nil
}

// siteURL is where the starter serves; see its Taskfile.
const siteURL = "http://127.0.0.1:8092"

// appURL is where the app of "One package in your own app" serves.
const appURL = "http://127.0.0.1:8093"

// startServer starts the site in the background with line, such as
// "WEBTHINGS_ADMIN_LANGUAGE=en task dev", and waits until it answers. The
// first start downloads and builds go-webthings, which takes a while.
func (t *run) startServer(ctx context.Context, line string) error {
	return t.startServerAt(ctx, line, siteURL)
}

// startServerAt starts a server in the background with line and waits until
// it answers at url.
func (t *run) startServerAt(ctx context.Context, line, url string) error {
	if answers(url) {
		return fmt.Errorf("%s already answers: stop what runs there first", url)
	}

	log.Printf("%s: $ %s", t.slug, line)

	t.log = &syncBuffer{}
	t.server = exec.Command("sh", "-c", line)
	t.server.Dir = t.dir
	t.server.Env = t.readerEnv()
	t.server.Stdout = t.log
	t.server.Stderr = t.log
	// Its own process group, so stopServer also stops what task started.
	t.server.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := t.server.Start(); err != nil {
		return err
	}

	t.stopped = make(chan error, 1)

	go func() {
		t.stopped <- t.server.Wait()
	}()

	deadline := time.After(10 * time.Minute)

	for !answers(url) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline:
			return fmt.Errorf("the site did not start in ten minutes:\n%s", t.log.String())
		case err := <-t.stopped:
			t.server = nil

			return fmt.Errorf("the site stopped (%v):\n%s", err, t.log.String())
		case <-time.After(time.Second):
		}
	}

	log.Printf("%s: the site answers at %s", t.slug, url)

	return nil
}

func (t *run) stopServer() {
	if t.server == nil || t.server.Process == nil {
		return
	}

	_ = syscall.Kill(-t.server.Process.Pid, syscall.SIGTERM)
	if err := <-t.stopped; err != nil {
		// Ended by the signal, as asked.
		log.Printf("%s: the site stopped: %v", t.slug, err)
	}
	t.server = nil
}

// adopt takes over the site that the run of a tutorial before left running:
// it keeps running when that run ends, and stops with t.
func (t *run) adopt(before *run) {
	t.server, t.stopped, t.log = before.server, before.stopped, before.log
	before.server = nil
}

func answers(url string) bool {
	client := http.Client{Timeout: 2 * time.Second}

	resp, err := client.Get(url + "/")
	if err != nil {
		return false
	}

	_ = resp.Body.Close()

	return true
}

// serverLog is what the site wrote to its terminal so far.
func (t *run) serverLog() string {
	if t.log == nil {
		return ""
	}

	return t.log.String()
}

// syncBuffer is a bytes.Buffer that the server's output and the run may use
// at the same time.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}
