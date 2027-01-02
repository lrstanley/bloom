// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"strconv"
	"testing"
	"time"

	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/widthtest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// checkWidth checks what build returns, which draws heart, at w×h.
func checkWidth(t *testing.T, w, h int, build func(heart string) bloom.Child) {
	t.Helper()
	widthtest.Check(t, w, h, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
		c := build(heart)
		return func() bloom.Child { return c }, nil
	})
}

func TestButtonWidth(t *testing.T) {
	t.Parallel()
	at := time.Unix(0, 0)
	for name, set := range map[string]func(b *Button, heart string){
		"plain":    func(*Button, string) {},
		"mnemonic": func(b *Button, _ string) { b.Mnemonic(true).Key(key.New("a", "a", "a")) },
		"glyph":    func(b *Button, heart string) { b.Glyph(heart) },
		"loading":  func(b *Button, _ string) { b.SetLoading(true) },
		"loading glyph": func(b *Button, heart string) {
			b.Glyph(heart + heart)
			b.SetLoading(true)
		},
		"status": func(b *Button, _ string) { b.Status(feedback.Denied, "no") },
		"key":    func(b *Button, _ string) { b.ShowKey(key.New("s", "s", "ctrl+s")) },
		"held": func(b *Button, _ string) {
			b.Hold(2 * time.Second)
			b.startHold(holdMouse)
			b.now = func() time.Time { return at.Add(time.Second) }
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, v := range style.Variants() {
				checkWidth(t, 40, 3, func(heart string) bloom.Child {
					b := NewButton("Save " + heart + " all").StylesFunc(func(sc style.Scope) ButtonStyles {
						st := ButtonStylesFor(sc, style.Primary, v)
						st.Open, st.Close = heart, heart
						return st
					})
					b.now = func() time.Time { return at }
					set(b, heart)
					return bloom.Row(bloom.Auto(b), bloom.Text("|"))
				})
			}
		})
	}
}

func TestChoiceWidth(t *testing.T) {
	t.Parallel()
	for _, look := range ChoiceLooks() {
		for _, across := range []bool{false, true} {
			for _, w := range []int{70, 24} {
				checkWidth(t, w, 12, func(heart string) bloom.Child {
					c := NewChoice(
						Option[int]{Value: 1, Label: heart + " One", Detail: "the first\nof " + heart + " all", Key: "o"},
						Option[int]{Value: 2, Label: "Two " + heart, Key: "t"},
						Option[int]{Value: 3, Label: "Three"},
					).Across(across).StylesFunc(func(sc style.Scope) ChoiceStyles {
						st := ChoiceStylesFor(sc, look, style.Primary)
						st.On, st.Open, st.Close = heart+"!", heart, heart
						return st
					})
					c.SetValue(2)
					return c
				})
			}
		}
	}
}

// The thumb slides from the cells it was on, as they are on the screen.
func TestChoiceSlideWidth(t *testing.T) {
	t.Parallel()
	checkWidth(t, 40, 3, func(heart string) bloom.Child {
		at := time.Unix(0, 0)
		c := NewChoice(
			Option[int]{Value: 1, Label: heart + heart + " One"}, Option[int]{Value: 2, Label: "Two"},
		).Look(Segments)
		c.now = func() time.Time { return at }
		c.choose(1)
		if c.slideFor.Duration == 0 {
			t.Error("the thumb doesn't slide")
		}
		at = at.Add(c.slideFor.Duration / 3)
		return c
	})
}

func TestToggleWidth(t *testing.T) {
	t.Parallel()
	for _, look := range ToggleLooks() {
		for _, state := range []CheckState{Unchecked, Checked, Mixed} {
			for _, trailing := range []bool{false, true} {
				for _, w := range []int{50, 20} {
					checkWidth(t, w, 8, func(heart string) bloom.Child {
						toggle := func(label string) *Toggle {
							return NewCheckbox(label).SetState(state).Trailing(trailing).StylesFunc(func(sc style.Scope) ToggleStyles {
								st := ToggleStylesFor(sc, look, style.Primary)
								st.Open, st.Close = heart, heart
								if !look.Switch() || look == OnOff {
									st.On, st.Mixed = heart+"1", heart+" 2"
								}
								return st
							})
						}
						return bloom.Column(
							toggle(heart+" first "+heart).Detail("what "+heart+" it does when it's on"),
							NewGroup(toggle("All"), toggle("one "+heart), toggle("two")),
						)
					})
				}
			}
		}
	}
}

func TestRatingWidth(t *testing.T) {
	t.Parallel()
	for _, glyphs := range []func(heart string) RatingGlyphs{
		func(heart string) RatingGlyphs { return RatingGlyphs{Full: heart, Half: "-", Empty: "."} },
		func(heart string) RatingGlyphs { return RatingGlyphs{Full: heart + heart, Half: heart, Empty: "."} },
	} {
		for _, w := range []int{50, 22} {
			checkWidth(t, w, 2, func(heart string) bloom.Child {
				return NewRating().Half(true).ShowValue(true).Count(12).SetValue(2.5).
					Format(func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) + heart }).
					StylesFunc(func(sc style.Scope) RatingStyles {
						st := RatingStylesFor(sc, RatingStars, style.Warning)
						st.Glyphs = glyphs(heart)
						return st
					})
			})
		}
	}
}

// A click is on the symbol that's drawn there, whatever its width.
func TestRatingClickWidth(t *testing.T) {
	t.Parallel()
	m := NewRating()
	st := m.styles.Get()
	st.Glyphs = RatingGlyphs{Full: widthtest.Emoji, Empty: "."}
	st.Space = 0
	m.Styles(st)
	bloom.New().Render(40, 2, m)
	if got := m.scoreAt(&st, 2); got != 3 {
		t.Errorf("the third cell stands for %v, not 3", got)
	}
}

func TestSliderWidth(t *testing.T) {
	t.Parallel()
	for _, look := range SliderLooks() {
		for _, vertical := range []bool{false, true} {
			for _, w := range []int{50, 20} {
				checkWidth(t, w, 12, func(heart string) bloom.Child {
					return NewRange().Label(heart+" Volume").LabelWidth(10).Look(look).Vertical(vertical).ShowValue(true).
						TickEvery(25).Format(func(v float64) string { return strconv.Itoa(int(v)) + heart }).
						SetRange(20, 70)
				})
			}
		}
	}
}
