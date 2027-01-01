// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ghostty

import (
	"strconv"

	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/reel/vt"
)

// named are the keys that don't type a character.
var named = func() map[rune]string {
	m := map[rune]string{
		tea.KeyEnter: "ENTER", tea.KeyEscape: "ESCAPE", tea.KeyTab: "TAB", tea.KeyBackspace: "BACKSPACE",
		tea.KeyUp: "ARROW_UP", tea.KeyDown: "ARROW_DOWN", tea.KeyLeft: "ARROW_LEFT", tea.KeyRight: "ARROW_RIGHT",
		tea.KeyHome: "HOME", tea.KeyEnd: "END", tea.KeyPgUp: "PAGE_UP", tea.KeyPgDown: "PAGE_DOWN",
		tea.KeyInsert: "INSERT", tea.KeyDelete: "DELETE", tea.KeyBegin: "NUMPAD_BEGIN",
		tea.KeyFind: "HOME", tea.KeySelect: "END",

		tea.KeyKpEnter: "NUMPAD_ENTER", tea.KeyKpEqual: "NUMPAD_EQUAL", tea.KeyKpMultiply: "NUMPAD_MULTIPLY",
		tea.KeyKpPlus: "NUMPAD_ADD", tea.KeyKpComma: "NUMPAD_COMMA", tea.KeyKpMinus: "NUMPAD_SUBTRACT",
		tea.KeyKpDecimal: "NUMPAD_DECIMAL", tea.KeyKpDivide: "NUMPAD_DIVIDE", tea.KeyKpSep: "NUMPAD_SEPARATOR",
		tea.KeyKpUp: "NUMPAD_UP", tea.KeyKpDown: "NUMPAD_DOWN", tea.KeyKpLeft: "NUMPAD_LEFT", tea.KeyKpRight: "NUMPAD_RIGHT",
		tea.KeyKpPgUp: "NUMPAD_PAGE_UP", tea.KeyKpPgDown: "NUMPAD_PAGE_DOWN", tea.KeyKpHome: "NUMPAD_HOME",
		tea.KeyKpEnd: "NUMPAD_END", tea.KeyKpInsert: "NUMPAD_INSERT", tea.KeyKpDelete: "NUMPAD_DELETE",
		tea.KeyKpBegin: "NUMPAD_BEGIN",

		tea.KeyCapsLock: "CAPS_LOCK", tea.KeyScrollLock: "SCROLL_LOCK", tea.KeyNumLock: "NUM_LOCK",
		tea.KeyPrintScreen: "PRINT_SCREEN", tea.KeyPause: "PAUSE", tea.KeyMenu: "CONTEXT_MENU",
		tea.KeyMediaPlayPause: "MEDIA_PLAY_PAUSE", tea.KeyMediaStop: "MEDIA_STOP", tea.KeyMediaNext: "MEDIA_TRACK_NEXT",
		tea.KeyMediaPrev: "MEDIA_TRACK_PREVIOUS", tea.KeyLowerVol: "AUDIO_VOLUME_DOWN", tea.KeyRaiseVol: "AUDIO_VOLUME_UP",
		tea.KeyMute: "AUDIO_VOLUME_MUTE",

		tea.KeyLeftShift: "SHIFT_LEFT", tea.KeyRightShift: "SHIFT_RIGHT", tea.KeyLeftCtrl: "CONTROL_LEFT",
		tea.KeyRightCtrl: "CONTROL_RIGHT", tea.KeyLeftAlt: "ALT_LEFT", tea.KeyRightAlt: "ALT_RIGHT",
		tea.KeyLeftSuper: "META_LEFT", tea.KeyRightSuper: "META_RIGHT",
	}
	for i := range rune(10) {
		m[tea.KeyKp0+i] = "NUMPAD_" + strconv.Itoa(int(i))
	}
	for i := range rune(25) {
		m[tea.KeyF1+i] = "F" + strconv.Itoa(int(i)+1)
	}
	return m
}()

func (e *emulator) Key(k tea.KeyMsg) {
	if _, ok := k.(tea.KeyPressMsg); !ok {
		return // the encoder only has presses
	}
	key, ok := keyOf(k.Key())
	if !ok {
		return
	}
	if b, err := e.t.EncodeKey(key); err == nil && len(b) > 0 {
		e.reply(b)
	}
}

// keyOf returns a key as the emulator's. ok is false if it doesn't have it.
func keyOf(k tea.Key) (key vt.Key, ok bool) {
	var mods vt.Mods
	for _, m := range [...]struct {
		from tea.KeyMod
		to   vt.Mods
	}{{tea.ModShift, vt.ModShift}, {tea.ModCtrl, vt.ModCtrl}, {tea.ModAlt, vt.ModAlt}, {tea.ModMeta, vt.ModAlt}, {tea.ModSuper, vt.ModSuper}} {
		if k.Mod.Contains(m.from) {
			mods |= m.to
		}
	}
	if code, has := named[k.Code]; has {
		return vt.Key{Code: code, Text: k.Text, Mods: mods}, true
	}
	if k.Code > 0x10ffff || k.Code < ' ' {
		return vt.Key{Text: k.Text, Mods: mods}, k.Text != "" // such as for several characters at once
	}
	key = vt.RuneKey(k.Code) // that's without shift, or on terminals that don't tell, with it
	key.Mods |= mods
	switch {
	case k.Text != "":
		key.Text = k.Text
	case key.Code != "" && mods&(vt.ModCtrl|vt.ModSuper) != 0:
		key.Text = ""
	}
	return key, true
}
