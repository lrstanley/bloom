// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/feedback"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show draws c without its styles, and without the spaces at the ends of its
// lines.
func show(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// A save button shows its key, which presses it from anywhere.
func Example() {
	sc := style.Default().Scope
	save := control.NewButton("Save").Glyph("✓").
		Key(key.New("app.save", "save", "ctrl+s")).
		Styles(control.ButtonStylesFor(sc, style.Primary, style.Solid)).
		OnPress(func() tea.Cmd {
			fmt.Println("saved")
			return nil
		})

	fmt.Println(show(save, 30, 1))
	// A program that routes keys itself passes them on. One that routes them
	// with Root.Key doesn't need to.
	save.HandleKey(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	// Output:
	//  ✓ Save ctrl+s
	// saved
}

// Every variant, in one tone.
func ExampleButtonStylesFor() {
	sc := style.Default().Scope
	var row []bloom.Child
	for _, v := range style.Variants() {
		row = append(row, control.NewButton("Save").Styles(control.ButtonStylesFor(sc, style.Primary, v)))
	}
	fmt.Println(show(bloom.Row(row...).Gap(1), 40, 1))
	// Output:
	//  Save   Save  [ Save ]  Save  Save
}

// A boxed button is three rows tall.
func ExampleBoxedButtonStylesFor() {
	sc := style.Default().Scope
	b := control.NewButton("Save").Styles(control.BoxedButtonStylesFor(sc, style.Primary, style.Outline))
	fmt.Println(show(b, 20, 3))
	// Output:
	// ╭──────╮
	// │ Save │
	// ╰──────╯
}

// The key shows as an underlined letter of the label.
func ExampleButton_Mnemonic() {
	b := control.NewButton("Open").Key(key.New("app.open", "open", "o")).Mnemonic(true)
	fmt.Println(show(b, 20, 1))
	// Output:
	//  Open
}

// A button that can't run says why, and pressing it runs nothing.
func ExampleButton_Status() {
	b := control.NewButton("Deploy").Status(feedback.Denied, "needs a green build").
		OnPress(func() tea.Cmd {
			fmt.Println("deployed")
			return nil
		})
	fmt.Println(show(b, 20, 1))
	b.Press()
	// Output:
	//  ⊘ Deploy
}

// A choice of deploy strategies as radio buttons. One of them can't
// be chosen.
func ExampleNewChoice() {
	c := control.NewChoice(
		control.Option[string]{Value: "rolling", Label: "Rolling", Detail: "one pod at a time"},
		control.Option[string]{Value: "bluegreen", Label: "Blue/green", Detail: "swap all at once"},
		control.Option[string]{Value: "canary", Label: "Canary", Disabled: true, Why: "needs a service mesh"},
	).OnChange(func(msg control.ChoiceMsg[string]) tea.Cmd {
		fmt.Println("chose", msg.Value)
		return nil
	})

	fmt.Println(show(c, 30, 5))
	// A program that routes keys itself passes them on. One that routes them
	// with Root.Key doesn't need to.
	c.Focus()
	c.HandleKey(tea.KeyPressMsg{Code: tea.KeyDown})
	// Canary, the last option, can't be chosen, so the choice doesn't use
	// this down.
	c.HandleKey(tea.KeyPressMsg{Code: tea.KeyDown})
	// Output:
	// (•) Rolling
	//     one pod at a time
	// ( ) Blue/green
	//     swap all at once
	// ( ) Canary
	// chose bluegreen
}

// Every look of a choice.
func ExampleChoiceStylesFor() {
	sc := style.Default().Scope
	for _, look := range control.ChoiceLooks() {
		c := control.NewChoice(
			control.Option[int]{Value: 1, Label: "Day"},
			control.Option[int]{Value: 7, Label: "Week"},
			control.Option[int]{Value: 30, Label: "Month"},
		).Styles(control.ChoiceStylesFor(sc, look, style.Primary)).Across(true)
		c.SetValue(7)
		fmt.Println(show(c, 50, 3))
	}
	// Output:
	// ( ) Day  (•) Week  ( ) Month
	// │ Day  Week  Month │
	// ╭───────╮ ╭───────╮ ╭───────╮
	// │ Day   │ │ Week  │ │ Month │
	// ╰───────╯ ╰───────╯ ╰───────╯
	// ‹ Week  ›
}

// The radio marks, the ends of segments and the arrows of a cycle are
// strings in the styles, so they can be any characters.
func ExampleChoiceStyles_marks() {
	st := control.ChoiceStylesFor(style.Default().Scope, control.Radios, style.Primary)
	st.On, st.Off = "[x]", "[ ]"
	c := control.NewChoice(
		control.Option[string]{Value: "s", Label: "Small"},
		control.Option[string]{Value: "l", Label: "Large"},
	).Styles(st)
	fmt.Println(show(c, 20, 2))

	st = control.ChoiceStylesFor(style.Default().Scope, control.Cycle, style.Primary)
	st.Open, st.Close = "<", ">"
	fmt.Println(show(c.Styles(st), 20, 1))
	// Output:
	// [x] Small
	// [ ] Large
	// < Small >
}

// A required choice starts with none chosen, and is invalid until the user
// chooses an option. Use it in a form that needs an answer, for example.
func ExampleChoice_Required() {
	c := control.NewChoice(
		control.Option[string]{Value: "s", Label: "Small"},
		control.Option[string]{Value: "l", Label: "Large"},
	).Required(true)
	fmt.Println(c.Check())
	fmt.Println(show(c, 20, 3))
	// Output:
	// required
	// ( ) Small
	// ( ) Large
	// ✗ required
}

// An option's key chooses it. The key's letter is underlined in the label.
func ExampleOption_key() {
	c := control.NewChoice(
		control.Option[string]{Value: "a", Label: "Apples", Key: "a"},
		control.Option[string]{Value: "p", Label: "Pears", Key: "p"},
	).Across(true)
	c.Focus()
	c.HandleKey(tea.KeyPressMsg{Code: 'p', Text: "p"})
	v, _ := c.Value()
	fmt.Println(v)
	// Output:
	// p
}

// A checkbox with a detail under its label, flipped by its key.
func ExampleNewCheckbox() {
	deploys := control.NewCheckbox("Deploys").Detail("when one fails or is promoted").
		OnChange(func(msg control.ToggleMsg) tea.Cmd {
			fmt.Println("deploys", msg.State)
			return nil
		})
	fmt.Println(show(deploys, 40, 2))
	// A program that routes keys itself passes them on. One that routes them
	// with Root.Key doesn't need to.
	deploys.Focus()
	deploys.HandleKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	fmt.Println(show(deploys, 40, 1))
	// Output:
	// [ ] Deploys
	//     when one fails or is promoted
	// deploys checked
	// [x] Deploys
}

// A switch, for a setting that takes effect at once.
func ExampleNewSwitch() {
	deploy := control.NewSwitch("Auto-deploy")
	fmt.Println(show(deploy, 30, 1))
	deploy.SetChecked(true)
	fmt.Println(show(deploy, 30, 1))
	// Output:
	// ○─── Auto-deploy
	// ━━━● Auto-deploy
}

// Every look of a toggle, checked and unchecked.
func ExampleToggleStylesFor() {
	sc := style.Default().Scope
	for _, look := range control.ToggleLooks() {
		st := control.ToggleStylesFor(sc, look, style.Primary)
		on := control.NewCheckbox("On").Styles(st).SetChecked(true)
		off := control.NewCheckbox("Off").Styles(st)
		fmt.Println(show(bloom.Row(on, off).Gap(2), 40, 1))
	}
	// Output:
	// [x] On  [ ] Off
	// ☑ On  ☐ Off
	// ━━━● On  ○─── Off
	// ━━━● On  ●━━━ Off
	// ···● On  ●··· Off
	// [  ■] On  [■  ] Off
	// (  ●) On  (●  ) Off
	// [  ON ] On  [ OFF ] Off
	// (  ●) On  (●  ) Off
}

// A volume with ticks, which a program can set and the keys can step. A click
// on a tick sets the slider to it.
func ExampleNewSlider() {
	volume := control.NewSlider().Label("Volume").ShowValue(true).
		Format(func(v float64) string { return fmt.Sprintf("%.0f%%", v) }).
		TickEvery(50).SetValue(50).
		OnChange(func(msg control.SliderMsg) tea.Cmd {
			fmt.Println("volume is", msg.Value)
			return nil
		})
	fmt.Println(show(volume, 34, 3))
	volume.StepBy(5)
	// Output:
	// Volume ━━━━━━━━━━━●──────────  50%
	//        ╵          ╵         ╵
	//        0%        50%     100%
	// volume is 55
}

// A range has a thumb at each end. Tab goes from the first to the second.
func ExampleNewRange() {
	ports := control.NewRange().Label("Ports").ShowValue(true).
		Min(8000).Max(9000).Step(10).SetRange(8200, 8700)
	fmt.Println(show(ports, 38, 1))
	fmt.Println(ports.Range())
	// Output:
	// Ports ────●━━━━━━━━━━●────── 8200–8700
	// 8200 8700
}

// The faders of a mixer, which go up the screen.
func ExampleSlider_Vertical() {
	fader := func(name string, value float64) *control.Slider {
		return control.NewSlider().Label(name).Vertical(true).SetValue(value)
	}
	mixer := bloom.Row(fader("L", 75), fader("R", 50), fader("S", 0)).Gap(2)
	fmt.Println(show(mixer, 20, 6))
	// Output:
	// │  │  │
	// ●  │  │
	// ┃  ●  │
	// ┃  ┃  │
	// ┃  ┃  ●
	// L  R  S
}

// Every look of a slider.
func ExampleSliderStylesFor() {
	sc := style.Default().Scope
	for _, look := range control.SliderLooks() {
		s := control.NewSlider().Styles(control.SliderStylesFor(sc, look, style.Primary)).SetValue(40)
		fmt.Println(show(s, 21, 1))
	}
	// Output:
	// ━━━━━━━━●────────────
	// ████████┃░░░░░░░░░░░░
}

// A score in words, which the user picks by a click or a key.
func ExampleNewRating() {
	words := []string{"not rated", "awful", "poor", "fine", "good", "superb"}
	service := control.NewRating().ShowValue(true).SetValue(3).
		Format(func(v float64) string { return words[int(v)] }).
		OnChange(func(msg control.RatingMsg) tea.Cmd {
			fmt.Println("rated", msg.Value)
			return nil
		})
	fmt.Println(show(service, 20, 1))
	service.Rate(4)
	fmt.Println(show(service, 20, 1))
	// Output:
	// ★★★☆☆ fine
	// rated 4
	// ★★★★☆ good
}

// An average, which can't be changed, to the nearest half.
func ExampleRating_ReadOnly() {
	average := control.NewRating().ReadOnly(true).SetValue(4.4).ShowValue(true).Count(1284)
	fmt.Println(show(average, 24, 1))
	// Output:
	// ★★★★½ 4.4 (1,284)
}

// Every look of a rating, and one with symbols of its own.
func ExampleRatingStylesFor() {
	sc := style.Default().Scope
	for _, look := range control.RatingLooks() {
		st := control.RatingStylesFor(sc, look, look.Tone())
		fmt.Println(show(control.NewRating().Styles(st).ReadOnly(true).SetValue(3.5), 10, 1))
	}
	st := control.RatingStylesFor(sc, control.RatingDots, style.Success)
	st.Glyphs = control.RatingGlyphs{Full: "■", Half: "◧", Empty: "□"}
	fmt.Println(show(control.NewRating().Styles(st).ReadOnly(true).SetValue(3.5), 10, 1))
	// Output:
	// ★★★½☆
	// ♥♥♥½♡
	// ●●●◐○
	// ■■■◧□
}

// A group under a select-all, which is mixed while only some of its items
// are checked. Flipping it checks every item that can be changed. Billing
// can't be changed, so the select-all stays mixed.
func ExampleNewGroup() {
	all := control.NewCheckbox("Notify me about")
	g := control.NewGroup(all,
		control.NewCheckbox("Deploys").SetChecked(true),
		control.NewCheckbox("Incidents"),
		control.NewCheckbox("Billing").Status(feedback.Denied, "admins only"),
	)
	fmt.Println(show(g, 30, 4))
	all.Flip()
	fmt.Println(all.State())
	fmt.Println(show(g, 30, 4))
	// Output:
	// [-] Notify me about
	//     [x] Deploys
	//     [ ] Incidents
	//     [ ] ⊘ Billing
	// mixed
	// [-] Notify me about
	//     [x] Deploys
	//     [x] Incidents
	//     [ ] ⊘ Billing
}
