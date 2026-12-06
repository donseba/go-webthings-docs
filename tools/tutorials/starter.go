package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// copyStarter does what a tutorial's gonew line does, from a starter checkout
// instead of the released starter: with -starter, a tutorial is followed with
// an unreleased change of the starter. It copies the files git tracks, as
// they are in the checkout, into the folder gonew would make, and renames the
// module as gonew does. The line is "go run …/gonew@latest <src> <dst>".
func (t *run) copyStarter(line string) error {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return fmt.Errorf("%q: want a source and a destination module", line)
	}

	module := fields[len(fields)-1]
	target := filepath.Join(t.dir, path.Base(module))

	listed, err := exec.Command("git", "-C", t.starter, "ls-files", "-z").Output()
	if err != nil {
		return fmt.Errorf("listing the starter's files: %w", err)
	}

	for name := range strings.SplitSeq(strings.TrimRight(string(listed), "\x00"), "\x00") {
		if err := copyFile(filepath.Join(t.starter, name), filepath.Join(target, name)); err != nil {
			return err
		}
	}

	gomod := filepath.Join(target, "go.mod")

	source, err := os.ReadFile(gomod)
	if err != nil {
		return err
	}

	first, rest, _ := strings.Cut(string(source), "\n")
	if !strings.HasPrefix(first, "module ") {
		return fmt.Errorf("%s does not start with its module", gomod)
	}

	if err := os.WriteFile(gomod, []byte("module "+module+"\n"+rest), 0o644); err != nil {
		return err
	}

	log.Printf("%s: copied the starter from %s into %s, instead of gonew", t.slug, t.starter, target)

	return nil
}

// useCore points the site that a gonew line made at the go-webthings
// checkout of -webthings, instead of the released version the starter
// requires: with -core, a tutorial is followed with an unreleased change of
// go-webthings.
func (t *run) useCore(ctx context.Context, line string) error {
	fields := strings.Fields(line)
	site := filepath.Join(t.dir, path.Base(fields[len(fields)-1]))

	commands := [][]string{
		{"go", "mod", "edit", "-replace", "github.com/donseba/go-webthings=" + t.core},
		{"go", "mod", "tidy"},
	}

	for _, args := range commands {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = site
		cmd.Env = t.readerEnv()

		output, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s: %w\n%s", strings.Join(args, " "), err, output)
		}
	}

	log.Printf("%s: the site uses go-webthings from %s", t.slug, t.core)

	return nil
}

func copyFile(from, to string) error {
	body, err := os.ReadFile(from)
	if err != nil {
		return err
	}

	info, err := os.Stat(from)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}

	return os.WriteFile(to, body, info.Mode().Perm())
}
