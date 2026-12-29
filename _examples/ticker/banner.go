// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"fmt"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback/alert"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// bannerKeys are the banner's bindings. The banner's layer isn't in the
// frame while the banner is hidden. The model therefore puts these bindings
// on the outermost node, from banner.handlers.
type bannerKeys struct {
	Show key.Binding
}

func defaultBannerKeys() bannerKeys {
	return bannerKeys{Show: key.New("banner.show", "banner", "b")}
}

var _ = key.Register(defaultBannerKeys())

// banner is an alert that slides in at the top right, holds, and slides out
// again.
type banner struct {
	keys     bannerKeys
	presence anim.Presence // shows the banner for a while
	alert    *alert.Alert
	alerts   int // how many alerts have been shown
}

// newBanner returns the banner, hidden.
func newBanner() banner {
	return banner{
		keys:  defaultBannerKeys(),
		alert: alert.New("").Tone(style.Warning).Look(alert.Bordered).Glyph("◆"),
		presence: anim.NewPresence(
			anim.Duration(400*time.Millisecond),
			anim.Ease(anim.OutCubic),
			anim.FPS(60),
		),
	}
}

// show shows the next alert for 2.4 seconds.
func (b *banner) show() tea.Cmd {
	b.alerts++
	return b.presence.ShowFor(2400 * time.Millisecond)
}

// handlers returns the handlers of the banner's bindings. They must go on a
// node that is there while the banner is hidden.
func (b *banner) handlers() []key.Handler {
	return []key.Handler{key.Do(b.keys.Show, b.show)}
}

// Layer returns the banner's layer, with an alert about the stock with the
// given name, in theme t.
func (b *banner) Layer(t *style.Theme, name string) bloom.LayerNode {
	b.alert.Title(fmt.Sprintf("Alert %d: %s", b.alerts, name))
	return bloom.Layer(bloom.Box(lipgloss.NewStyle(), b.alert).Theme(t.On(style.Raised))).
		Anchor(bloom.End, bloom.Start).
		Offset(0, 3).
		Margin(1).
		Presence(b.presence, fx.Slide{From: fx.Right}, fx.Fade{})
}
