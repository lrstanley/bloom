// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/petals/input/textedit"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/snapshot"
)

// These tests compare frames with steep's snapshots in testdata. Run them
// with UPDATE_SNAPSHOTS=true to write new snapshots.

// states builds an input in each state worth drawing, with the styles of a
// look.
var states = []struct {
	name  string
	build func(st Styles) *Text
}{
	{"placeholder", func(st Styles) *Text {
		in := NewText().Styles(st).Label("name").Placeholder("enter a service name")
		in.Blur()
		return in
	}},
	{"focused", func(st Styles) *Text {
		return NewText().Styles(st).Label("name").Placeholder("enter a service name")
	}},
	{"ghost", func(st Styles) *Text {
		return NewText().Styles(st).Prefix("$").Suggest(Complete("kubectl rollout status deploy/api")).
			SetValue("kubectl ro")
	}},
	{"adorned", func(st Styles) *Text {
		in := NewText().Styles(st).Label("Branch").Prefix("@").Suffix("git").Limit(40).Counter(true).
			Clearable(true).SetValue("feat/petals")
		in.Blur()
		return in
	}},
	{"invalid", func(st Styles) *Text {
		in := NewText().Styles(st).Label("Port").Limit(5).Counter(true).
			Validate(func(string) error { return errors.New("must be between 1 and 65535") }).
			SetValue("80800")
		in.Check()
		return in
	}},
	{"disabled", func(st Styles) *Text {
		return NewText().Styles(st).Label("Region").SetValue("us-east-1").Disabled(true)
	}},
	{"marks", func(st Styles) *Text {
		in := NewText().Styles(st).Label("Reply").Marks(mentions).SetValue("ask @sam about ")
		in.InsertChip(textedit.Chip{Label: "trace.json"}, nil)
		return in
	}},
}

var looks = []struct {
	name string
	look Look
}{{"inset", Inset}, {"boxed", Boxed}, {"underline", Underline}, {"inline", Inline}}

func TestTextLooks(t *testing.T) {
	t.Parallel()

	sc := style.Default().Scope // the terminal's own 16 colors
	for _, look := range looks {
		for _, size := range [][2]int{{44, 5}, {18, 5}} {
			for _, state := range states {
				t.Run(fmt.Sprintf("%s-%s-%dx%d", look.name, state.name, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					in := state.build(StylesFor(sc, look.look))
					snapshot.RequireEqual(t, bloom.New().Render(size[0], size[1], in))
				})
			}
		}
	}
}

func TestTextNoColor(t *testing.T) {
	t.Parallel()

	sc := style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope
	for _, look := range looks {
		for _, state := range states {
			t.Run(look.name+"-"+state.name, func(t *testing.T) {
				t.Parallel()
				in := state.build(StylesFor(sc, look.look))
				snapshot.RequireEqual(t, bloom.New().Render(44, 5, in))
			})
		}
	}
}

const commitMessage = `fix(router): keep the trailing slash

The matcher trimmed "/" before comparing, so /api/ and /api hit different handlers.`

// areaStates builds an area in each state worth drawing, with the styles of
// a look.
var areaStates = []struct {
	name  string
	build func(st Styles) *Area
}{
	{"placeholder", func(st Styles) *Area {
		a := NewArea().Styles(st).Label("Notes").Rows(1, 4).Limit(500).Counter(true).
			Placeholder("Anything the reviewer should know…")
		a.Blur()
		return a
	}},
	{"focused", func(st Styles) *Area {
		return NewArea().Styles(st).Label("Notes").Rows(2, 4).Placeholder("Anything the reviewer should know…")
	}},
	{"scrolled", func(st Styles) *Area {
		return NewArea().Styles(st).Label("Commit message").Rows(2, 4).Limit(500).Counter(true).
			SetValue(commitMessage)
	}},
	{"numbered", func(st Styles) *Area {
		a := NewArea().Styles(st).Label("hosts").Rows(2, 4).LineNumbers(true).Wrap(bloom.WrapNone).
			SetValue("127.0.0.1 localhost\n10.0.4.12 api.internal.example.com api")
		a.Editor().SetCursor(bloom.Pos{}, false)
		return a
	}},
	{"invalid", func(st Styles) *Area {
		a := NewArea().Styles(st).Label("Reply").Rows(2, 4).Prompt("> ").Required(true)
		a.Check()
		a.Blur()
		return a
	}},
	{"disabled", func(st Styles) *Area {
		return NewArea().Styles(st).Label("Notes").Rows(1, 4).SetValue("signed off by the release team").Disabled(true)
	}},
	{"marks", func(st Styles) *Area {
		return NewArea().Styles(st).Label("Reply").Rows(2, 4).Marks(mentions).SetValue("ask @sam about it,\nor @mei")
	}},
	{"chips", chipArea},
	{"chips-blurred", func(st Styles) *Area {
		a := chipArea(st)
		a.Blur()
		return a
	}},
	{"chips-disabled", func(st Styles) *Area { return chipArea(st).Disabled(true) }},
}

// chipArea returns an area with a folded paste and an attached file in its text.
func chipArea(st Styles) *Area {
	a := NewArea().Styles(st).Label("Message").Rows(2, 5).FoldPastes(5, 0).SetValue("Why does ")
	a.Update(tea.PasteMsg{Content: strings.Repeat("panic: nil map\n", 48)}, nil)
	a.Editor().Insert(" fail? See ")
	a.InsertChip(textedit.Chip{Label: "report.pdf"}, nil)
	return a
}

func TestAreaLooks(t *testing.T) {
	t.Parallel()

	sc := style.Default().Scope // the terminal's own 16 colors
	for _, look := range looks {
		for _, size := range [][2]int{{44, 8}, {20, 8}} {
			for _, state := range areaStates {
				t.Run(fmt.Sprintf("%s-%s-%dx%d", look.name, state.name, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					a := state.build(StylesFor(sc, look.look))
					snapshot.RequireEqual(t, bloom.New().Render(size[0], size[1], a))
				})
			}
		}
	}
}

func TestAreaNoColor(t *testing.T) {
	t.Parallel()

	sc := style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope
	for _, look := range looks {
		for _, state := range areaStates {
			t.Run(look.name+"-"+state.name, func(t *testing.T) {
				t.Parallel()
				a := state.build(StylesFor(sc, look.look))
				snapshot.RequireEqual(t, bloom.New().Render(44, 8, a))
			})
		}
	}
}

// pinStates builds a PIN in each state worth drawing, with the styles of a
// look.
var pinStates = []struct {
	name  string
	build func(st PINStyles) *PIN
}{
	{"typing", func(st PINStyles) *PIN {
		return NewPIN(6).Styles(st).Label("Code").SetValue("482")
	}},
	{"blurred", func(st PINStyles) *PIN {
		in := NewPIN(6).Styles(st).Label("Code").SetValue("482")
		in.Blur()
		return in
	}},
	{"grouped", func(st PINStyles) *PIN {
		return NewPIN(6).Styles(st).Group(3).Mask(true).Placeholder("·").SetValue("4829")
	}},
	{"invalid", func(st PINStyles) *PIN {
		in := NewPIN(6).Styles(st).Label("Code").SetValue("482")
		in.Check()
		return in
	}},
	{"disabled", func(st PINStyles) *PIN {
		return NewPIN(6).Styles(st).Label("Code").SetValue("482917").Disabled(true)
	}},
}

func TestPINLooks(t *testing.T) {
	t.Parallel()

	sc := style.Default().Scope // the terminal's own 16 colors
	for _, look := range looks {
		for _, size := range [][2]int{{36, 6}, {18, 6}} {
			for _, state := range pinStates {
				t.Run(fmt.Sprintf("%s-%s-%dx%d", look.name, state.name, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					in := state.build(PINStylesFor(sc, look.look))
					snapshot.RequireEqual(t, bloom.New().Render(size[0], size[1], in))
				})
			}
		}
	}
}

func TestPINNoColor(t *testing.T) {
	t.Parallel()

	sc := style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope
	for _, look := range looks {
		for _, state := range pinStates {
			t.Run(look.name+"-"+state.name, func(t *testing.T) {
				t.Parallel()
				in := state.build(PINStylesFor(sc, look.look))
				snapshot.RequireEqual(t, bloom.New().Render(36, 6, in))
			})
		}
	}
}

// secretStates builds a Secret in each state worth drawing, with the styles
// of a look.
var secretStates = []struct {
	name  string
	build func(st SecretStyles) *Secret
}{
	{"empty", func(st SecretStyles) *Secret {
		return NewSecret().Styles(st).Label("Password").Placeholder("at least 12 characters").Strength(EstimateStrength)
	}},
	{"hidden", func(st SecretStyles) *Secret {
		return NewSecret().Styles(st).Label("Password").Strength(EstimateStrength).SetValue("Tr0ub4dor&3xk")
	}},
	{"typing", func(st SecretStyles) *Secret {
		in := NewSecret().Styles(st).Label("Passphrase").Mask(SecretLabel).SetValue("hunter2")
		in.Update(tea.PasteMsg{Content: "abc"}, nil) // replaces the value
		return in
	}},
	{"revealed", func(st SecretStyles) *Secret {
		in := NewSecret().Styles(st).Label("Password").Copyable(true).SetValue("Tr0ub4dor&3xk")
		in.now = func() time.Time { return time.Unix(0, 0) }
		in.Reveal()
		return in
	}},
	{"paste-only", func(st SecretStyles) *Secret {
		return NewSecret().Styles(st).Label("API token").PasteOnly(true)
	}},
	{"pasted", func(st SecretStyles) *Secret {
		in := NewSecret().Styles(st).Label("API token").PasteOnly(true).Mask(SecretBullets).Revealable(false).Copyable(true)
		at := time.Unix(0, 0)
		in.now = func() time.Time { return at }
		in.Update(tea.PasteMsg{Content: "ghp_16C7e42F292c6912E7710c838347Ae178B4a"}, nil)
		at = at.Add(time.Second) // when the mask no longer shows the edit
		return in
	}},
	{"invalid", func(st SecretStyles) *Secret {
		in := NewSecret().Styles(st).Label("Passphrase").Mask(SecretLabel).SetValue("hunter2")
		in.SetErr(errors.New("wrong passphrase"))
		in.Blur()
		return in
	}},
	{"disabled", func(st SecretStyles) *Secret {
		return NewSecret().Styles(st).Label("Password").SetValue("hunter2").Disabled(true)
	}},
}

func TestSecretLooks(t *testing.T) {
	t.Parallel()

	sc := style.Default().Scope // the terminal's own 16 colors
	for _, look := range looks {
		for _, size := range [][2]int{{48, 5}, {20, 5}} {
			for _, state := range secretStates {
				t.Run(fmt.Sprintf("%s-%s-%dx%d", look.name, state.name, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					in := state.build(SecretStylesFor(sc, look.look))
					snapshot.RequireEqual(t, bloom.New().Render(size[0], size[1], in), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

func TestSecretNoColor(t *testing.T) {
	t.Parallel()

	sc := style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope
	for _, look := range looks {
		for _, state := range secretStates {
			t.Run(look.name+"-"+state.name, func(t *testing.T) {
				t.Parallel()
				in := state.build(SecretStylesFor(sc, look.look))
				snapshot.RequireEqual(t, bloom.New().Render(48, 5, in), snapshot.WithSpinners(true))
			})
		}
	}
}

// numberStates builds a number in each state worth drawing, with the styles
// of a look and a stepper.
var numberStates = []struct {
	name  string
	build func(st NumberStyles) *Number
}{
	{"blurred", func(st NumberStyles) *Number {
		in := NewNumber().Styles(st).Label("Timeout").Suffix("ms").Min(0).Max(5000).Thousands(",").SetValue(1250)
		in.Blur()
		return in
	}},
	{"focused", func(st NumberStyles) *Number {
		return NewNumber().Styles(st).Label("Replicas").Min(0).Max(10).SetValue(10)
	}},
	{"editing", func(st NumberStyles) *Number {
		in := NewNumber().Styles(st).Label("Scale").Suffix("×").Min(0).Max(4).Step(0.05)
		for _, r := range "0.7" {
			in.HandleKey(tea.KeyPressMsg{Code: r, Text: string(r)}, nil)
		}
		return in
	}},
	{"invalid", func(st NumberStyles) *Number {
		in := NewNumber().Styles(st).Label("Port").Min(1).Max(65535).SetValue(80).
			SetErr(errors.New("needs root"))
		in.Blur()
		return in
	}},
	{"track", func(st NumberStyles) *Number {
		return NewNumber().Styles(st).Min(0).Max(1).Step(0.05).Track(12).SetValue(0.45)
	}},
	{"disabled", func(st NumberStyles) *Number {
		return NewNumber().Styles(st).Label("Zoom").Min(10).Max(200).Track(8).SetValue(80).Disabled(true)
	}},
}

var steppers = []Stepper{Sides, Stacked, Arrows, Bare}

func TestNumberLooks(t *testing.T) {
	t.Parallel()

	sc := style.Default().Scope // the terminal's own 16 colors
	for _, look := range looks {
		for _, stepper := range steppers {
			for _, size := range [][2]int{{40, 5}, {18, 5}} {
				for _, state := range numberStates {
					t.Run(fmt.Sprintf("%s-%s-%s-%dx%d", look.name, stepper, state.name, size[0], size[1]), func(t *testing.T) {
						t.Parallel()
						in := state.build(NumberStylesFor(sc, look.look, stepper))
						snapshot.RequireEqual(t, bloom.New().Render(size[0], size[1], in), snapshot.WithSpinners(true))
					})
				}
			}
		}
	}
}

func TestNumberNoColor(t *testing.T) {
	t.Parallel()

	sc := style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope
	for _, look := range looks {
		for _, stepper := range steppers {
			for _, state := range numberStates {
				t.Run(fmt.Sprintf("%s-%s-%s", look.name, stepper, state.name), func(t *testing.T) {
					t.Parallel()
					in := state.build(NumberStylesFor(sc, look.look, stepper))
					snapshot.RequireEqual(t, bloom.New().Render(40, 5, in), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

// maskedStates builds a masked input in each state worth drawing, with the
// styles of a look.
var maskedStates = []struct {
	name  string
	build func(st Styles) *Masked
}{
	{"placeholder", func(st Styles) *Masked {
		in := NewMasked(DateMask()).Styles(st).Label("Date")
		in.Blur()
		return in
	}},
	{"typing", func(st Styles) *Masked {
		in := NewMasked(MACMask()).Styles(st).Label("MAC")
		in.Update(tea.PasteMsg{Content: "3c:22:f"}, nil)
		return in
	}},
	{"adorned", func(st Styles) *Masked {
		return NewMasked(DurationMask()).Styles(st).Label("TTL").Prefix("~").Suffix("= 5,400s").
			Clearable(true).SetValue("90m").SetActive(1)
	}},
	{"choice", func(st Styles) *Masked {
		in := NewMasked(TimeMask("02 Jan 2006")).Styles(st).Label("Date").SetValue("28 Nov 2026").SetActive(1)
		in.HandleKey(tea.KeyPressMsg{Code: 'j', Text: "j"}, nil)
		return in
	}},
	{"invalid", func(st Styles) *Masked {
		in := NewMasked(IPv4Mask()).Styles(st).Label("IPv4").SetValue("10.0.300.12")
		in.Check()
		return in.SetActive(1)
	}},
	{"invalid-active", func(st Styles) *Masked {
		in := NewMasked(CIDRMask()).Styles(st).Label("CIDR").SetValue("10.0.0.0/64")
		in.Check()
		return in.SetActive(4)
	}},
	{"disabled", func(st Styles) *Masked {
		return NewMasked(DateMask()).Styles(st).Label("Date").SetValue("2026-11-28").Disabled(true)
	}},
}

func TestMaskedLooks(t *testing.T) {
	t.Parallel()

	sc := style.Default().Scope // the terminal's own 16 colors
	for _, look := range looks {
		for _, size := range [][2]int{{44, 5}, {18, 5}} {
			for _, state := range maskedStates {
				t.Run(fmt.Sprintf("%s-%s-%dx%d", look.name, state.name, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					in := state.build(StylesFor(sc, look.look))
					snapshot.RequireEqual(t, bloom.New().Render(size[0], size[1], in))
				})
			}
		}
	}
}

func TestMaskedNoColor(t *testing.T) {
	t.Parallel()

	sc := style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope
	for _, look := range looks {
		for _, state := range maskedStates {
			t.Run(look.name+"-"+state.name, func(t *testing.T) {
				t.Parallel()
				in := state.build(StylesFor(sc, look.look))
				snapshot.RequireEqual(t, bloom.New().Render(44, 5, in))
			})
		}
	}
}

// editableStates builds an editable in each state worth drawing, with the
// styles of a look.
var editableStates = []struct {
	name  string
	build func(st EditableStyles) *Editable
}{
	{"rest", func(st EditableStyles) *Editable {
		in := NewEditable().Styles(st).Label("Name").SetValue("api-gateway")
		in.Blur()
		return in
	}},
	{"focused", func(st EditableStyles) *Editable {
		return NewEditable().Styles(st).Label("Budget").Prefix("$").Suffix("/mo").SetValue("1250")
	}},
	{"hovered", func(st EditableStyles) *Editable {
		in := NewEditable().Styles(st).Label("Region").SetValue("eu-west-1")
		in.Blur()
		in.hovered = true
		return in
	}},
	{"empty", func(st EditableStyles) *Editable {
		in := NewEditable().Styles(st).Label("Notes").Placeholder("add a note")
		in.Blur()
		return in
	}},
	{"editing", func(st EditableStyles) *Editable {
		in := NewEditable().Styles(st).Label("Owner").Width(14).SetValue("liam.stanley")
		in.Edit()
		return in
	}},
	{"invalid", func(st EditableStyles) *Editable {
		in := NewEditable().Styles(st).Label("Port").Width(8).
			Validate(func(string) error { return errors.New("1-65535") }).SetValue("8080")
		in.Edit()
		in.HandleKey(tea.KeyPressMsg{Code: '0', Text: "0"}, nil)
		in.Submit()
		return in
	}},
	{"saved", func(st EditableStyles) *Editable {
		in := NewEditable().Styles(st).Label("Team").SetValue("platform")
		in.Saving()
		in.SaveDone(nil)
		return in
	}},
	{"disabled", func(st EditableStyles) *Editable {
		return NewEditable().Styles(st).Label("ID").SetValue("svc-4821").Disabled(true)
	}},
}

func TestEditableLooks(t *testing.T) {
	t.Parallel()

	sc := style.Default().Scope // the terminal's own 16 colors
	for _, look := range looks {
		for _, size := range [][2]int{{50, 5}, {20, 5}} {
			for _, state := range editableStates {
				t.Run(fmt.Sprintf("%s-%s-%dx%d", look.name, state.name, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					in := state.build(EditableStylesFor(sc, look.look, PencilOnHover))
					snapshot.RequireEqual(t, bloom.New().Render(size[0], size[1], in))
				})
			}
		}
	}
}

func TestEditableNoColor(t *testing.T) {
	t.Parallel()

	sc := style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope
	for _, look := range looks {
		for _, state := range editableStates {
			t.Run(look.name+"-"+state.name, func(t *testing.T) {
				t.Parallel()
				in := state.build(EditableStylesFor(sc, look.look, PencilOnHover))
				snapshot.RequireEqual(t, bloom.New().Render(50, 5, in))
			})
		}
	}
}

func TestEditableCues(t *testing.T) {
	t.Parallel()

	depths := map[string]style.Scope{
		"16":       style.Default().Scope,
		"no-color": style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope,
	}
	for name, sc := range depths {
		for _, cue := range []Cue{PencilOnHover, Pencil, Underlined} {
			t.Run(name+"-"+cue.String(), func(t *testing.T) {
				t.Parallel()
				rows := make([]bloom.Child, 0, len(editableStates))
				for _, state := range editableStates {
					rows = append(rows, bloom.Auto(state.build(EditableStylesFor(sc, Inline, cue))))
				}
				snapshot.RequireEqual(t, bloom.New().Render(50, len(rows), bloom.Column(rows...)))
			})
		}
	}
}
