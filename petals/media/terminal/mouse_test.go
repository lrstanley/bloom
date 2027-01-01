// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal

import (
	"image"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestMouseEncoding(t *testing.T) {
	t.Parallel()
	at := func(b tea.MouseButton, mod tea.KeyMod) tea.Mouse { return tea.Mouse{Button: b, Mod: mod} }
	click, release := tea.MouseClickMsg(at(tea.MouseLeft, 0)), tea.MouseReleaseMsg(at(tea.MouseLeft, 0))
	p := image.Pt(2, 4)
	far := image.Pt(300, 4)
	for name, tt := range map[string]struct {
		mode MouseMode
		enc  MouseEncoding
		down tea.MouseButton // from before
		msg  tea.MouseMsg
		at   image.Point
		want string
	}{
		"off":            {MouseOff, EncodingSGR, 0, click, p, ""},
		"press":          {MouseClick, EncodingSGR, 0, click, p, "\x1b[<0;3;5M"},
		"release":        {MouseClick, EncodingSGR, tea.MouseLeft, release, p, "\x1b[<0;3;5m"},
		"release of any": {MouseClick, EncodingSGR, tea.MouseRight, tea.MouseReleaseMsg{}, p, "\x1b[<2;3;5m"},
		"modifiers":      {MouseClick, EncodingSGR, 0, tea.MouseClickMsg(at(tea.MouseRight, tea.ModCtrl|tea.ModAlt)), p, "\x1b[<26;3;5M"},
		"wheel":          {MouseClick, EncodingSGR, 0, tea.MouseWheelMsg(at(tea.MouseWheelDown, 0)), p, "\x1b[<65;3;5M"},
		"motion":         {MouseMotion, EncodingSGR, 0, tea.MouseMotionMsg{}, p, "\x1b[<35;3;5M"},
		"only drags":     {MouseDrag, EncodingSGR, 0, tea.MouseMotionMsg{}, p, ""},
		"drag":           {MouseDrag, EncodingSGR, tea.MouseLeft, tea.MouseMotionMsg{}, p, "\x1b[<32;3;5M"},
		"only clicks":    {MouseClick, EncodingSGR, tea.MouseLeft, tea.MouseMotionMsg{}, p, ""},
		"same cell":      {MouseMotion, EncodingSGR, 0, tea.MouseMotionMsg{}, image.Pt(0, 0), ""},
		"x10 press":      {MousePress, EncodingX10, 0, tea.MouseClickMsg(at(tea.MouseLeft, tea.ModCtrl)), p, "\x1b[M #%"},
		"x10 release":    {MousePress, EncodingX10, tea.MouseLeft, release, p, ""},
		"x10 wheel":      {MousePress, EncodingX10, 0, tea.MouseWheelMsg(at(tea.MouseWheelUp, 0)), p, ""},
		"old":            {MouseClick, EncodingX10, 0, click, p, "\x1b[M #%"},
		"old release":    {MouseClick, EncodingX10, tea.MouseLeft, release, p, "\x1b[M##%"},
		"old and far":    {MouseClick, EncodingX10, 0, click, far, ""},
		"utf8":           {MouseClick, EncodingUTF8, 0, click, far, "\x1b[M ō%"},
		"utf8 and far":   {MouseClick, EncodingUTF8, 0, click, image.Pt(3000, 1), ""},
		"urxvt":          {MouseClick, EncodingURXVT, 0, click, far, "\x1b[32;301;5M"},
		"pixels":         {MouseClick, EncodingPixels, 0, click, p, "\x1b[<0;26;91M"},
	} {
		m := mouse{button: tt.down}
		if got := m.encode(tt.msg, tt.at, Modes{Mouse: tt.mode, Encoding: tt.enc}); got != tt.want {
			t.Errorf("%s: %q was sent, want %q", name, got, tt.want)
		}
	}
}

func TestProgressBar(t *testing.T) {
	t.Parallel()
	for p, want := range map[Progress]tea.ProgressBarState{
		{}:                                    tea.ProgressBarNone,
		{State: ProgressNormal, Percent: 30}:  tea.ProgressBarDefault,
		{State: ProgressBusy}:                 tea.ProgressBarIndeterminate,
		{State: ProgressError, Percent: 30}:   tea.ProgressBarError,
		{State: ProgressWarning, Percent: 30}: tea.ProgressBarWarning,
	} {
		got := p.Bar()
		if want == tea.ProgressBarNone {
			if got != nil {
				t.Errorf("no progress has the bar %+v", got)
			}
			continue
		}
		if got == nil || got.State != want || got.Value != p.Percent {
			t.Errorf("%+v has the bar %+v", p, got)
		}
	}
}

// The frames don't allocate once there's one of each.
func TestFrameResize(t *testing.T) { //nolint:paralleltest // It counts allocations.
	f := &frame{}
	f.resize(10, 5)
	f.cells[49].Content = "x"
	f.resize(5, 5)
	f.resize(10, 5)
	if f.cells[49].Content != "" {
		t.Error("it kept a text that isn't shown anymore")
	}
	if n := testing.AllocsPerRun(10, func() { f.resize(3, 3); f.resize(10, 5) }); n > 0 {
		t.Errorf("%v allocations", n)
	}
}
