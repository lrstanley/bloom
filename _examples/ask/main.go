// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command ask deploys a made-up project, and asks what it has to know on the way, with
// the ask petal. It's a plain command, so what it asked and did stays in the terminal.
//
// What it asks depends on the answers before. Only production asks for a token and
// whether to go on, and only after the build is done. The token has to start with "tok_".
//
// The -look flag picks the look: columns, marks or guide. With -yes, or without a
// terminal, it asks nothing, and uses the defaults. Everything it asks and shows goes to
// stderr, and the address of the deployment also to stdout if that's piped:
//
//	go run ./ask -yes | cat
//
// Keys: enter answers, and esc or ctrl+c cancels, also while it works.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"bloomfx.dev/petals/ask"
	"charm.land/lipgloss/v2"
)

// deploy is what the command does, and how.
type deploy struct {
	*ask.Session

	pace time.Duration // how long a small piece of work takes
}

// production is the environment that asks for more.
const production = "production"

var name = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func main() {
	look := flag.String("look", "columns", "how it looks: columns, marks or guide")
	yes := flag.Bool("yes", false, "ask nothing, and use the defaults")
	pace := flag.Duration("pace", 120*time.Millisecond, "how long a small piece of work takes")
	flag.Parse()

	d := deploy{Session: ask.New().Unattended(*yes), pace: *pace}
	for _, l := range ask.Looks() {
		if l.String() == *look {
			d.Look(l)
		}
	}
	url, err := d.run(context.Background())
	switch {
	case errors.Is(err, ask.ErrCanceled):
		os.Exit(130) // as if ctrl+c had ended it
	case err != nil:
		fmt.Fprintln(os.Stderr, "ask:", err)
		os.Exit(1)
	}
	if info, statErr := os.Stdout.Stat(); statErr == nil && info.Mode()&os.ModeCharDevice == 0 {
		fmt.Println(url)
	}
}

// run asks, builds and deploys, and returns the address of the deployment.
func (d deploy) run(ctx context.Context) (string, error) {
	started := time.Now()
	d.Title("Deploy")

	project, err := d.Text("Project").Default("tui-web").Help("Lowercase letters, digits and dashes.").
		Validate(func(s string) error {
			if !name.MatchString(s) {
				return errors.New("only lowercase letters, digits and dashes")
			}
			return nil
		}).Ask(ctx)
	if err != nil {
		return "", err
	}
	target, err := d.Select("Environment",
		ask.Option[string]{Value: "preview", Label: "Preview", Detail: "an address of its own"},
		ask.Option[string]{Value: production, Label: "Production", Detail: "what everyone sees"},
		ask.Option[string]{Value: "staging", Label: "Staging", Disabled: true, Why: "someone else is on it"},
	).Default("preview").Ask(ctx)
	if err != nil {
		return "", err
	}
	regions, err := d.MultiSelect("Regions",
		ask.Option[string]{Value: "fra", Label: "Frankfurt"},
		ask.Option[string]{Value: "iad", Label: "Virginia"},
		ask.Option[string]{Value: "sin", Label: "Singapore"},
	).Default([]string{"fra"}).Required().Ask(ctx)
	if err != nil {
		return "", err
	}

	err = d.build(ctx)
	if err != nil {
		return "", err
	}
	if target == production {
		err = d.confirm(ctx, project)
		if err != nil {
			return "", err
		}
	}
	err = d.upload(ctx, len(regions))
	if err != nil {
		return "", err
	}

	url := "https://" + project + ".dev"
	if target != production {
		url = "https://" + project + "-" + target + ".dev"
	}
	d.Line(strings.ToUpper(target[:1])+target[1:], url)
	d.End(lipgloss.NewStyle().Bold(true).Render("Ready") + " in " + time.Since(started).Round(100*time.Millisecond).String())
	return url, nil
}

// build builds the project.
func (d deploy) build(ctx context.Context) error {
	return d.Steps(ctx,
		ask.Step{Label: "Install", Run: func(ctx context.Context, w *ask.Work) error {
			return d.work(ctx, w, "fetching ultraviolet", "fetching ansi", "fetching lipgloss")
		}},
		ask.Step{Label: "Build", Run: func(ctx context.Context, w *ask.Work) error {
			return d.work(ctx, w, "compiling pages", "compiling styles", "writing 42 files")
		}},
		ask.Step{Label: "Check links", Run: func(ctx context.Context, w *ask.Work) error {
			if err := d.work(ctx, w, "checking /docs", "checking /blog"); err != nil {
				return err
			}
			w.Warn("2 links redirect")
			return nil
		}},
	)
}

// confirm asks what has to be known before anything in production changes.
func (d deploy) confirm(ctx context.Context, project string) error {
	_, err := d.Password("Token").Required().Validate(func(s string) error {
		if !strings.HasPrefix(s, "tok_") {
			return errors.New(`a token starts with "tok_"`)
		}
		return nil
	}).Ask(ctx)
	if err != nil {
		return err
	}
	ok, err := d.Confirm("Replace " + project + " in production?").Ask(ctx)
	if err == nil && !ok {
		err = ask.ErrCanceled
	}
	return err
}

// upload uploads what was built to n regions.
func (d deploy) upload(ctx context.Context, n int) error {
	size := 20 * n
	return d.Progress(ctx, "Upload", float64(size), func(ctx context.Context, w *ask.Work) error {
		for range size {
			if err := d.wait(ctx, d.pace/4); err != nil {
				return err
			}
			w.Add(1)
		}
		w.Label("Uploaded")
		return nil
	})
}

// work prints lines, one after the other.
func (d deploy) work(ctx context.Context, w *ask.Work, lines ...string) error {
	for _, line := range lines {
		w.Print(line)
		if err := d.wait(ctx, 3*d.pace); err != nil {
			return err
		}
	}
	return nil
}

// wait waits for t to pass, or for ctx to be done.
func (deploy) wait(ctx context.Context, t time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(t):
		return nil
	}
}
