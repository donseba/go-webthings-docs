package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// recordTerminal records the tutorial's ```sh blocks being typed and run in
// an empty folder, with VHS, as the animated image name. The site's start is
// the last thing it shows: the recording waits for the site to serve, then
// stops it.
func (t *run) recordTerminal(ctx context.Context, shell []string, name string) error {
	if t.quick {
		return nil
	}
	dir := filepath.Join(t.work, "terminal")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	path := filepath.Join(t.images, name)

	var tape strings.Builder

	fmt.Fprintf(&tape, "Output %q\n", path)
	tape.WriteString(`Set Shell "bash"
Set FontSize 15
Set Width 1240
Set Height 300
Set Padding 18
Set TypingSpeed 25ms
Set WindowBar Colorful
Hide
`)
	// No job control: the terminal of a recording may not change process
	// groups, and bash would say so on screen.
	fmt.Fprintf(&tape, "Type \"set +m; cd '%s' && export GOWORK=off PS1='$ ' && clear\"\nEnter\nShow\nSleep 500ms\n", dir)

	for _, block := range shell {
		for line := range strings.SplitSeq(strings.TrimSpace(block), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}

			fmt.Fprintf(&tape, "Type %q\nSleep 400ms\nEnter\n", line)

			switch {
			case strings.Contains(line, "gonew"):
				tape.WriteString("Wait+Screen@180s /initialized/\nSleep 800ms\n")
			case strings.HasSuffix(line, "task dev"):
				tape.WriteString("Wait+Screen@600s /serving/\nSleep 3s\nCtrl+C\nSleep 800ms\n")
			default:
				tape.WriteString("Sleep 500ms\n")
			}
		}
	}

	file := filepath.Join(t.work, "terminal.tape")
	if err := os.WriteFile(file, []byte(tape.String()), 0o644); err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, "vhs", file)
	cmd.Dir = t.work
	cmd.Env = t.readerEnv()

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("vhs: %w\n%s", err, output)
	}

	info, err := os.Stat(path)
	if err != nil {
		return err
	}

	log.Printf("%s: wrote %s (%d kB)", t.slug, path, info.Size()/1024)

	return nil
}
