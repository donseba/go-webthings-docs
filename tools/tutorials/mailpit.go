package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// mailpitURL is where Mailpit shows the mail it caught; it takes mail on
// port 1025.
const mailpitURL = "http://127.0.0.1:8025"

// startMailpit starts Mailpit in the background with line, as a reader runs
// it in a terminal of its own, and waits until it answers.
func (t *run) startMailpit(ctx context.Context, line string) error {
	if answers(mailpitURL) {
		return fmt.Errorf("%s already answers: stop what runs on port 8025 first", mailpitURL)
	}

	log.Printf("%s: $ %s", t.slug, line)

	t.mailpit = exec.Command("sh", "-c", line)
	t.mailpit.Dir = t.dir
	t.mailpit.Env = t.readerEnv()
	t.mailpit.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := t.mailpit.Start(); err != nil {
		return err
	}

	for range 40 {
		if answers(mailpitURL) {
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}

	return fmt.Errorf("no answer from Mailpit at %s", mailpitURL)
}

func (t *run) stopMailpit() {
	if t.mailpit == nil || t.mailpit.Process == nil {
		return
	}

	_ = syscall.Kill(-t.mailpit.Process.Pid, syscall.SIGTERM)
	_ = t.mailpit.Wait()
	t.mailpit = nil
}

// caught is a message in Mailpit, as its API describes one.
type caught struct {
	ID      string
	Subject string
	To      []address
	ReplyTo []address
	Text    string
	HTML    string
}

type address struct {
	Name    string
	Address string
}

// waitForMail waits a few seconds for a message to to in Mailpit whose
// subject contains subject, and returns it in full.
func waitForMail(to, subject string) (caught, error) {
	for range 40 {
		var list struct {
			Messages []caught
		}

		if err := mailpitAPI(http.MethodGet, "/api/v1/messages", &list); err != nil {
			return caught{}, err
		}

		for _, message := range list.Messages {
			if strings.Contains(message.Subject, subject) && sentTo(message, to) {
				var full caught

				err := mailpitAPI(http.MethodGet, "/api/v1/message/"+message.ID, &full)

				return full, err
			}
		}

		time.Sleep(250 * time.Millisecond)
	}

	return caught{}, fmt.Errorf("no mail to %s about %q arrived in Mailpit", to, subject)
}

func sentTo(message caught, to string) bool {
	for _, a := range message.To {
		if strings.EqualFold(a.Address, to) {
			return true
		}
	}

	return false
}

// mailpitAPI calls Mailpit's API and decodes its answer into into, when
// into is not nil.
func mailpitAPI(method, path string, into any) error {
	request, err := http.NewRequest(method, mailpitURL+path, nil)
	if err != nil {
		return err
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer func() {
		_ = response.Body.Close()
	}()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("mailpit %s %s: %s", method, path, response.Status)
	}

	if into == nil {
		return nil
	}

	return json.NewDecoder(response.Body).Decode(into)
}
