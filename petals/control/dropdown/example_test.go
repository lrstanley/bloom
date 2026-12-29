// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown_test

import (
	"errors"
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control/dropdown"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show returns s without its styles, and without the spaces at the ends of
// its lines.
func show(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// A select of a few plans, with one picked.
func Example() {
	plan := dropdown.New(
		dropdown.Option[string]{Value: "free", Label: "Free"},
		dropdown.Option[string]{Value: "team", Label: "Team"},
		dropdown.Option[string]{Value: "business", Label: "Business"},
	).Label("Plan")
	plan.SetValue("team")

	fmt.Println(show(bloom.Render(24, 1, plan)))
	// Output:
	// Plan  Team            ▾
}

// With previewing on, the field and the page show the option under the
// cursor as it moves. Closing the menu without picking puts the value back.
func ExampleSelect_OnPreview() {
	// Use a theme with motion off, so that the menu is fully open in the
	// first frame. No program runs here to draw the frames of a fade.
	sc := style.New(style.Derive(style.Colors{}, style.Depth16), style.WithMotion(anim.Off)).Scope
	page := "Frankfurt"
	region := dropdown.New(
		dropdown.Option[string]{Value: "Dublin", Detail: "eu-west-1"},
		dropdown.Option[string]{Value: "Frankfurt", Detail: "eu-central-1"},
		dropdown.Option[string]{Value: "Paris", Detail: "eu-west-3"},
	).Styles(dropdown.DefaultSelectStyles(sc)).OnPreview(func(msg dropdown.PreviewMsg[string]) tea.Cmd {
		page = msg.Value
		return nil
	})
	region.SetValue("Frankfurt")

	ui := bloom.New()
	layout := bloom.Column(bloom.Fixed(1, region), bloom.Fill(nil))
	region.Open()
	ui.Render(30, 7, layout)
	region.HandleKey(tea.KeyPressMsg{Code: tea.KeyDown}, ui.Frame())

	fmt.Println(show(ui.Render(30, 7, layout)))
	fmt.Println("page:", page)
	// Output:
	//  Paris                      ▴
	// ╭────────────────────────────╮
	// │    Dublin     eu-west-1    │
	// │  ✓ Frankfurt  eu-central-1 │
	// │▎   Paris      eu-west-3    │
	// ╰───────────── esc restores ─╯
	// page: Paris
}

// A select in the Boxed look, with its label on the box's top border.
func ExampleSelectStylesFor() {
	sc := style.Default().Scope
	size := dropdown.New(
		dropdown.Option[int]{Value: 12, Label: "12 pt"},
		dropdown.Option[int]{Value: 14, Label: "14 pt"},
	).Label("Font size").Styles(dropdown.SelectStylesFor(sc, dropdown.Boxed))
	size.SetValue(14)

	fmt.Println(show(bloom.Render(24, 3, size)))
	// Output:
	// ╭─ Font size ──────────╮
	// │ 14 pt              ▾ │
	// ╰──────────────────────╯
}

// still returns a theme with motion off, so that a menu is fully open in the
// first frame. No program runs here to draw the frames of a fade.
func still() style.Scope {
	return style.New(style.Derive(style.Colors{}, style.Depth16), style.WithMotion(anim.Off)).Scope
}

// typeInto types s into c, one key at a time, as a program that routes keys
// itself does.
func typeInto(c interface {
	HandleKey(tea.KeyPressMsg, *bloom.Frame) (tea.Cmd, bool)
}, s string,
) {
	for _, r := range s {
		c.HandleKey(tea.KeyPressMsg{Code: r, Text: string(r)}, nil)
	}
}

// A combo narrows its options to those that match what's typed, best match
// first. A row after them offers to create an option for text that isn't
// one. Enter picks the option under the cursor.
func ExampleCombo() {
	service := dropdown.NewCombo(
		dropdown.Option[string]{Value: "checkout-api", Detail: "svc"},
		dropdown.Option[string]{Value: "kube-bench", Detail: "job"},
		dropdown.Option[string]{Value: "k8s-bundle-ctl", Detail: "svc"},
	).Styles(dropdown.DefaultComboStyles(still())).Placeholder("Search services").Creatable(true)

	layout := bloom.Column(bloom.Fixed(1, service), bloom.Fill(nil))
	typeInto(service, "kbn")
	fmt.Println(show(bloom.Render(30, 6, layout)))

	service.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	v, _ := service.Value()
	fmt.Println("picked:", v)
	// Output:
	//  kbn
	// ╭────────────────────────────╮
	// │▎   k8s-bundle-ctl  svc     │
	// │    kube-bench      job     │
	// │    + Create "kbn"          │
	// ╰────────────────────────────╯
	// picked: k8s-bundle-ctl
}

// A combo that only completes what's typed with ghost text, which tab
// accepts. Down and up go through the other options that complete the text.
func ExampleCombo_GhostOnly() {
	branch := dropdown.NewCombo(
		dropdown.Option[string]{Value: "main"},
		dropdown.Option[string]{Value: "feat/petals"},
		dropdown.Option[string]{Value: "feat/combo"},
	).Styles(dropdown.ComboStylesFor(still(), dropdown.Inline)).GhostOnly(true)

	typeInto(branch, "fe")
	branch.HandleKey(tea.KeyPressMsg{Code: tea.KeyDown}, nil)
	fmt.Println(show(bloom.Render(30, 1, branch)))

	branch.HandleKey(tea.KeyPressMsg{Code: tea.KeyTab}, nil)
	fmt.Println(show(bloom.Render(30, 1, branch)))
	// Output:
	// feat/combo               [tab]
	// feat/combo
}

// A free text combo takes what's typed as its value. If the text is an
// option's label, it picks that option.
func ExampleCombo_Strict() {
	tag := dropdown.NewCombo(
		dropdown.Option[string]{Value: "bug"},
		dropdown.Option[string]{Value: "feature"},
	).Strict(false).OnChange(func(msg dropdown.ChangeMsg[string]) tea.Cmd {
		fmt.Printf("value %q, text %q\n", msg.Value, msg.Text)
		return nil
	})

	typeInto(tag, "regression")
	tag.Blur()
	tag.Focus()
	tag.SetText("")
	typeInto(tag, "FEATURE")
	tag.Blur()
	// Output:
	// value "", text "regression"
	// value "feature", text "feature"
}

// A field for tags. Enter or a comma makes a tag of what's typed, and the menu
// suggests the options that match.
func ExampleTags() {
	topics := dropdown.NewTags(
		dropdown.Option[string]{Value: "lipgloss", Detail: "4,102"},
		dropdown.Option[string]{Value: "lipgloss-v2", Detail: "310"},
	).Styles(dropdown.TagsStylesFor(still(), dropdown.Boxed)).Label("Topics").Max(5).Counter(true)

	typeInto(topics, "go,tui,lip")
	layout := bloom.Column(bloom.Auto(topics), bloom.Fill(nil))
	fmt.Println(show(bloom.Render(36, 7, layout)))

	topics.HandleKey(tea.KeyPressMsg{Code: tea.KeyDown}, nil)
	topics.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	fmt.Println(topics.Value())
	// Output:
	// ╭─ Topics ─────────────────── 2/5 ─╮
	// │ [go ×] [tui ×] lipgloss    [tab] │
	// ╰──────────────────────────────────╯
	// ╭──────────────────────────────────╮
	// │▎   lipgloss     4,102            │
	// │    lipgloss-v2  310              │
	// ╰──────────────────────────────────╯
	// [go tui lipgloss-v2]
}

// A tag that isn't valid stays in the field, in the danger tone, until the user
// edits or removes it. The error shows under the field.
func ExampleTags_Validate() {
	labels := dropdown.NewTags().Validate(func(tag string) error {
		if strings.Contains(tag, " ") {
			return errors.New("no spaces allowed")
		}
		return nil
	})

	typeInto(labels, "go,bubble tea,")
	fmt.Println(show(bloom.Render(36, 2, labels)))
	// Output:
	// [go ×] [bubble tea ×]            ✗
	// "bubble tea": no spaces allowed
}
