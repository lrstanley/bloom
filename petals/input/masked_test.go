// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	del   = tea.KeyPressMsg{Code: tea.KeyDelete}
	end   = tea.KeyPressMsg{Code: tea.KeyEnd}
	pgUp  = tea.KeyPressMsg{Code: tea.KeyPgUp}
	ctrlU = tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	ctrlY = tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl}
)

// maskedHarness draws a masked input with a root, and passes it messages the
// way a program does.
type maskedHarness struct {
	t   *testing.T
	r   *bloom.Root
	in  *Masked
	w   int
	out string
}

func newMaskedHarness(t *testing.T, in *Masked, opts ...bloom.Option) *maskedHarness {
	t.Helper()
	hs := &maskedHarness{t: t, r: bloom.New(append(opts, bloom.WithClickDelay(false))...), in: in.Styles(plain()), w: 30}
	hs.draw()
	return hs
}

func (hs *maskedHarness) draw() { hs.out = screen(hs.r.ViewSize(hs.w, 3, hs.in)) }

func (hs *maskedHarness) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		hs.r.Update(msg)
		hs.in.Update(msg, hs.r.Frame())
		hs.draw()
	}
}

func (hs *maskedHarness) typed(s string) {
	for _, r := range s {
		hs.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (hs *maskedHarness) want(want string) {
	hs.t.Helper()
	if hs.out != want {
		hs.t.Fatalf("drew\n%s\nwant\n%s", hs.out, want)
	}
}

func (hs *maskedHarness) wantValue(want string) {
	hs.t.Helper()
	if got := hs.in.Value(); got != want {
		hs.t.Fatalf("got %q, want %q", got, want)
	}
}

// TestMaskedTyping checks the value that typing gives, with and without the
// literal text, and that no key puts in a character that doesn't belong.
func TestMaskedTyping(t *testing.T) {
	t.Parallel()

	upper := Template("AAA-99")
	upper.Segments[0].Map = unicode.ToUpper
	for _, tt := range []struct {
		name        string
		mask        Mask
		typed, want string
	}{
		{"date", DateMask(), "20261128", "2026-11-28"},
		{"date with literals", DateMask(), "2026-11-28", "2026-11-28"},
		{"date with slashes", DateMask(), "2026/1/5", "2026-01-05"},
		{"no month starts with 4", DateMask(), "2026428", "2026-04-28"},
		{"date with letters", DateMask(), "2x0y26a1b12c8", "2026-11-28"},
		{"date too long", DateMask(), "202611289", "2026-11-28"},
		{"short year", DateMask(), "26-11-28", ""},
		{"ipv4", IPv4Mask(), "10.0.4.12", "10.0.4.12"},
		{"ipv4 of full octets", IPv4Mask(), "192.168.100.200", "192.168.100.200"},
		{"ipv4 without zeros at the start", IPv4Mask(), "010.00.4.1", "10.0.4.1"},
		{"dots in an empty octet", IPv4Mask(), "..10..0.4.1", "10.0.4.1"},
		{"cidr", CIDRMask(), "10.0.0.0/24", "10.0.0.0/24"},
		{"mac", MACMask(), "3C22fb001A2b", "3c:22:fb:00:1a:2b"},
		{"mac with short bytes", MACMask(), "3c:2:fb:0:1a:2b", "3c:02:fb:00:1a:2b"},
		{"duration", DurationMask(), "1h30m", "1h30m00s"},
		{"duration of minutes", DurationMask(), "h45", "0h45m00s"},
		{"time", TimeMask("15:04"), "1430", "14:30"},
		{"no hour starts with 3", TimeMask("15:04:05"), "3:5:7", "03:05:07"},
		{"unpadded time", TimeMask(time.Kitchen), "930p", "9:30PM"},
		{"half of the day", TimeMask("03:04 PM"), "0230 pm", "02:30 PM"},
		{"half after one digit", TimeMask("03:04 PM"), "2:5a", "02:05 AM"},
		{"half typed again", TimeMask("03:04 PM"), "0230pa", "02:30 AM"},
		{"half in lowercase", TimeMask("03:04pm"), "0230P", "02:30pm"},
		{"day first", TimeMask("02/01/2006"), "28112026", "28/11/2026"},
		{"month first", TimeMask("01/02/2006"), "11/28/2026", "11/28/2026"},
		{"short year", TimeMask("06-01-02"), "261128", "26-11-28"},
		{"month by its first letter", TimeMask("02 Jan 2006"), "28n2026", "28 Nov 2026"},
		{"month by its name", TimeMask("02 Jan 2006"), "28 november 2026", "28 Nov 2026"},
		{"month cut short", TimeMask("02 Jan 2006"), "28 ju 2026", "28 Jun 2026"},
		{"long month", TimeMask("January 2, 2006"), "ma 5, 2026", "March 5, 2026"},
		{"offset", TimeMask("15:04 -07:00"), "1430-0530", "14:30 -05:30"},
		{"offset with a space", TimeMask("15:04 -07:00"), "14:30 +05:30", "14:30 +05:30"},
		{"offset without a colon", TimeMask("1504-0700"), "1430+0530", "1430+0530"},
		{"offset of hours", TimeMask("15:04-07"), "14:3-8", "14:03-08"},
		{"ipv4 and port", IPv4PortMask(), "10.0.4.12:8080", "10.0.4.12:8080"},
		{"color", HexColorMask(), "#FF6F91", "#ff6f91"},
		{"phone", Template("(999) 999-9999"), "(555) 123-4567", "(555) 123-4567"},
		{"phone of digits", Template("(999) 999-9999"), "5551234567", "(555) 123-4567"},
		{"mapped", upper, "abc12", "ABC-12"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			hs := newMaskedHarness(t, NewMasked(tt.mask))
			hs.typed(tt.typed)
			hs.wantValue(tt.want)
		})
	}
}

// TestMaskedCaret checks what's drawn as a value is typed: the empty slots,
// and the caret skipping the literals.
func TestMaskedCaret(t *testing.T) {
	hs := newMaskedHarness(t, NewMasked(DateMask()))
	hs.want(" _yyy-mm-dd")
	hs.typed("20")
	hs.want(" 20_y-mm-dd")
	hs.typed("26")
	hs.want(" 2026-_m-dd") // the year is full, so the caret is past the "-"
	hs.typed("1")
	hs.want(" 2026-1_-dd")
	hs.typed("/")
	hs.want(" 2026-01-_d")
	hs.typed("28")
	hs.want(" 2026-01-28_")
	hs.send(left)
	hs.want(" 2026-_1-28")
	hs.typed("4") // replaces the month, and moves on
	hs.want(" 2026-04-_8")
	hs.send(home)
	hs.want(" _026-04-28")
	hs.send(end)
	hs.want(" 2026-04-_8")

	hs = newMaskedHarness(t, NewMasked(IPv4Mask()))
	hs.want(" ___.___.___.___")
	hs.typed("10.0")
	hs.want(" 10.0____.___") // the caret is over the "."
}

func TestMaskedBackspace(t *testing.T) {
	hs := newMaskedHarness(t, NewMasked(DateMask()))
	hs.typed("202611")
	hs.want(" 2026-11-_d")
	hs.send(backspace) // skips the "-"
	hs.want(" 2026-1_-dd")
	hs.typed("2")
	hs.want(" 2026-12-_d")
	hs.send(backspace, backspace, backspace)
	hs.want(" 202_-mm-dd")

	// A backspace right after the caret moves on by itself corrects the segment
	// just typed, even if the next one is filled in.
	hs.in.SetValue("2026-11-28")
	hs.typed("2025")
	hs.want(" 2025-_1-28")
	hs.send(backspace)
	hs.want(" 202_-11-28")

	// In a segment moved to, it empties the segment, as typing replaces it.
	hs.in.SetValue("2026-11-28")
	hs.send(right, backspace)
	hs.want(" 2026-_m-28")
	hs.send(end, del)
	hs.want(" 2026-mm-_d")
	hs.send(home, backspace, backspace) // with nothing before it, it does nothing
	hs.want(" _yyy-mm-dd")

	hs.in.SetValue("2026-11-28")
	hs.send(end, ctrlW, ctrlW)
	hs.want(" 2026-_m-dd")
	hs.send(ctrlU)
	hs.want(" _yyy-mm-dd")
}

func TestMaskedStep(t *testing.T) {
	step := func(mask Mask, value string, keys ...tea.Msg) string {
		hs := newMaskedHarness(t, NewMasked(mask).SetValue(value))
		hs.send(keys...)
		return hs.in.Value()
	}
	for _, tt := range []struct{ name, got, want string }{
		{"up", step(DateMask(), "2026-11-28", end, up), "2026-11-29"},
		{"the last day of a month wraps", step(DateMask(), "2026-11-30", end, up), "2026-11-01"},
		{"and the first", step(DateMask(), "2024-02-01", end, down), "2024-02-29"},
		{"up by ten", step(DateMask(), "2026-11-28", pgUp), "2036-11-28"},
		{"an octet stops at its end", step(IPv4Mask(), "10.0.0.250", end, pgUp, up), "10.0.0.255"},
		{"from out of range", step(IPv4Mask(), "10.0.0.300", end, down), "10.0.0.255"},
		{"hex", step(MACMask(), "3c:22:fb:00:1a:0f", end, up), "3c:22:fb:00:1a:10"},
		{"a month's name", step(TimeMask("02 Jan 2006"), "28 Nov 2026", right, up), "28 Dec 2026"},
		{"a month's name wraps", step(TimeMask("02 Jan 2006"), "28 Nov 2026", right, up, up), "28 Jan 2026"},
		{"the half of the day", step(TimeMask("3:04PM"), "2:30PM", end, up), "2:30AM"},
		{"the half by ten", step(TimeMask("3:04PM"), "2:30PM", end, pgUp, pgUp), "2:30PM"},
		{"an hour of twelve", step(TimeMask("03:04 PM"), "12:30 PM", up), "01:30 PM"},
		{"a sign", step(TimeMask("-07:00"), "+05:30", down), "-05:30"},
		{"a channel", step(HexColorMask(), "#ff6f91", right, up), "#ff7091"},
		{"a channel at its end", step(HexColorMask(), "#ff6f91", up), "#ff6f91"},
		{"a default", step(DurationMask(), "1h", right, up), "1h01m00s"},
	} {
		if tt.got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.name, tt.got, tt.want)
		}
	}

	// Empty segments start from today.
	m := DateMask()
	m.Segments[0].Start, m.Segments[1].Start, m.Segments[2].Start = 2025, 2, 31
	if got := step(m, "", up, right, down, right, up); got != "2025-02-28" {
		t.Errorf("stepping an empty date gave %s", got)
	}

	// A segment that isn't a number leaves up to the program.
	in := NewMasked(Template("999-999"))
	if _, used := in.HandleKey(up, nil); used {
		t.Error("up was used without a range")
	}
}

// TestMaskedStepWheel checks that the wheel steps the segment only while the
// input has focus. Otherwise it's left to what's around the input.
func TestMaskedStepWheel(t *testing.T) {
	in := NewMasked(DateMask()).SetValue("2026-11-28")
	hs := newMaskedHarness(t, in)
	wheel := tea.MouseWheelMsg{X: 3, Y: 0, Button: tea.MouseWheelUp}
	hs.send(wheel)
	hs.wantValue("2027-11-28")
	in.Blur()
	hs.draw()
	hs.send(wheel)
	hs.wantValue("2027-11-28")
}

func TestMaskedPaste(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name        string
		mask        Mask
		value       string
		pasted      string
		want, drawn string
	}{
		{"digits", DateMask(), "", "20261128", "2026-11-28", ""},
		{"another separator", DateMask(), "", " 2026/1/5\n", "2026-01-05", ""},
		{"a time after the date", DateMask(), "", "2026-11-28T10:00:00Z", "2026-11-28", ""},
		{"over a value", DateMask(), "2020-01-01", "20261128", "2026-11-28", ""},
		{"escape sequences", DateMask(), "", "\x1b[1m2026\x1b[0m-11-28", "2026-11-28", ""},
		{"too many digits", DateMask(), "2020-01-01", "20261128103000", "2020-01-01", ""},
		{"the wrong order", DateMask(), "2020-01-01", "28/11/2026", "2020-01-01", ""},
		{"words", DateMask(), "2020-01-01", "tomorrow at 10", "2020-01-01", ""},
		{"part of a value", DateMask(), "", "2026-11", "", " 2026-11-_d"},
		{"an address with a port", IPv4Mask(), "", "10.0.4.12:8080", "10.0.4.12", ""},
		{"a long octet", IPv4Mask(), "", "10.0.4.1234", "", " ___.___.___.___"},
		{"mac with dashes", MACMask(), "", "3C-22-FB-00-1A-2B", "3c:22:fb:00:1a:2b", ""},
		{"mac with dots", MACMask(), "", "3c22.fb00.1a2b", "3c:22:fb:00:1a:2b", ""},
		{"minutes", DurationMask(), "", "90m", "1h30m00s", ""},
		{"seconds", DurationMask(), "", "5400", "1h30m00s", ""},
		{"spaced duration", DurationMask(), "", "1h 30m", "1h30m00s", ""},
		{"clock", DurationMask(), "", "01:30:15", "1h30m15s", ""},
		{"too many hours", DurationMask(), "2h", "1000h", "2h00m00s", ""},
		{"capitals", DurationMask(), "", "1H30M", "1h30m00s", ""},
		{"negative duration", DurationMask(), "2h", "-1h", "2h00m00s", ""},
		{"short negative duration", DurationMask(), "2h", "-5m", "2h00m00s", ""},
		{"a date with a month's name", DateMask(), "", "28 nov 2026", "2026-11-28", ""},
		{"a US date in words", DateMask(), "", "November 5, 2026", "2026-11-05", ""},
		{"an ISO date, day first", TimeMask("02/01/2006"), "", "2026-11-28", "28/11/2026", ""},
		{"digits of an ISO date, day first", TimeMask("02/01/2006"), "", "20261128", "28/11/2026", ""},
		{"digits, day first", TimeMask("02/01/2006"), "", "01102026", "01/10/2026", ""},
		{"a timestamp for a time", TimeMask("15:04"), "", "2026-11-28T14:30:15.25Z", "14:30", ""},
		{"a half for a 24-hour time", TimeMask("15:04"), "", "2:30 pm", "14:30", ""},
		{"a 24-hour time for a half", TimeMask("03:04 PM"), "", "14:30", "02:30 PM", ""},
		{"a time with the name of its zone", TimeMask("15:04"), "", "2026-11-28 14:30:00 UTC", "14:30", ""},
		{"a time with an offset without a colon", TimeMask("15:04"), "", "2026-11-28 14:30 +0530", "14:30", ""},
		{"an offset of digits", TimeMask("15:04 -07:00"), "", "14:30+0530", "14:30 +05:30", ""},
		{"an offset of hours", DateMask(), "", "2026-11-28 14:30:00+00", "2026-11-28", ""},
		{"a time as Go prints it", TimeMask(time.RFC3339), "", "2026-11-28 14:30:00.5 +0000 UTC", "2026-11-28T14:30:00+00:00", ""},
		{"a date in quotes", DateMask(), "", `"2026-11-28",`, "2026-11-28", ""},
		{"a date for a time", TimeMask("15:04"), "09:00", "2026-11-28", "09:00", ""},
		{"a date for a time and an offset", TimeMask("15:04 -07:00"), "", "2026-11-28", "", " _h:mm ±hh:mm"},
		{"a US date and time for a time", TimeMask("15:04"), "09:00", "11/28/2026 14:30", "09:00", ""},
		{"an ISO date for a day first and a time", TimeMask("02/01/2006 15:04"), "", "2026-11-28", "", " _d/mm/yyyy hh:mm"},
		{"a date for a date and a time", TimeMask("2006-01-02 15:04"), "", "2026-11-28", "", " 2026-11-28 _h:mm"},
		{"a time of digits", TimeMask("15:04"), "", "1430", "14:30", ""},
		{"a big text", DateMask(), "2020-01-01", "2026-11-28" + strings.Repeat(" and more", 1000), "2020-01-01", ""},
		{"midnight for a half", TimeMask("03:04 PM"), "", "00:15", "12:15 AM", ""},
		{"a time that could be either half", TimeMask("03:04 PM"), "", "02:30", "", " 02:30 _-"},
		{"a time without its seconds", TimeMask("15:04:05"), "", "14:30", "", " 14:30:_s"},
		{"a timestamp", TimeMask("2006-01-02 15:04 -07:00"), "", "2026-11-28T14:30:00+05:30", "2026-11-28 14:30 +05:30", ""},
		{"a timestamp of UTC", TimeMask(time.RFC3339), "", "2026-11-28T14:30:00.123Z", "2026-11-28T14:30:00+00:00", ""},
		{"a day that isn't in the month", DateMask(), "", "30 Feb 2026", "", " _yyy-mm-dd"},
		{"ipv4 and port", IPv4PortMask(), "", "10.0.4.12:8080", "10.0.4.12:8080", ""},
		{"ipv4 without its port", IPv4PortMask(), "", "10.0.4.12", "", " 10.0.4.12______"},
		{"a short color", HexColorMask(), "", "#F69", "#ff6699", ""},
		{"a color without its prefix", HexColorMask(), "", "ff6f91", "#ff6f91", ""},
		{"a color with alpha", HexColorMask(), "#000000", "#ff6f91cc", "#000000", ""},
		{"a color's name", HexColorMask(), "#000000", "red", "#000000", ""},
		{"phone", Template("+1 (999) 999-9999"), "", "+1 555.123.4567", "+1 (555) 123-4567", ""},
		{"phone without its prefix", Template("+1 (999) 999-9999"), "", "1555123456", "+1 (155) 512-3456", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			hs := newMaskedHarness(t, NewMasked(tt.mask).SetValue(tt.value))
			hs.send(tea.PasteMsg{Content: tt.pasted})
			hs.wantValue(tt.want)
			if tt.drawn != "" {
				hs.want(tt.drawn)
			}
		})
	}

	// Text for one segment goes in the segment the caret is in.
	hs := newMaskedHarness(t, NewMasked(DateMask()).SetValue("2026-11-28"))
	hs.send(right, tea.PasteMsg{Content: "3"})
	hs.wantValue("2026-03-28")

	// The paste key asks for the clipboard. Its text is ignored otherwise.
	hs.send(tea.ClipboardMsg{Content: "20250101"})
	hs.wantValue("2026-03-28")
	hs.send(ctrlV, tea.ClipboardMsg{Content: "20250101"})
	hs.wantValue("2025-01-01")
}

func TestMaskedValidation(t *testing.T) {
	var focus bloom.Focus
	submitted := 0
	in := NewMasked(IPv4Mask()).SetID("ip").FocusFrom(&focus).Required(true).
		OnSubmit(func(SubmitMsg) tea.Cmd { submitted++; return nil })
	focus.Set("ip")
	hs := newMaskedHarness(t, in, bloom.WithFocus(&focus))

	// An octet that's out of range shows its error once it's typed.
	hs.typed("10.0.30")
	hs.want(" 10.0.30____") // the caret is over the "."
	hs.typed("0")
	hs.want(" 10.0.300.___               ✗\noctet must be 0–255")
	hs.send(left, up)
	hs.want(" 10.0._55.___")

	// That it's incomplete shows when the focus leaves.
	if !errors.Is(in.Err(), ErrIncomplete) || in.ShowsErr() {
		t.Fatalf("got %v, shown: %v", in.Err(), in.ShowsErr())
	}
	focus.Set("elsewhere")
	hs.send(nil)
	hs.want(" 10.0.255.___               ✗\nincomplete")
	focus.Set("ip")
	hs.send(enter)
	if submitted != 0 {
		t.Fatal("submitted an incomplete value")
	}
	hs.send(end)
	hs.typed("7")
	hs.want(" 10.0.255.7_")
	hs.send(enter)
	if submitted != 1 {
		t.Fatalf("submitted %d times", submitted)
	}

	in.SetValue("")
	if !errors.Is(in.Err(), ErrRequired) {
		t.Fatalf("empty: got %v", in.Err())
	}

	// The program's own check sees only whole values.
	var seen []string
	in.Validate(func(v string) error { seen = append(seen, v); return errors.New("taken") })
	hs.typed("10.0.0.12")
	if !slices.Equal(seen, []string{"10.0.0.1", "10.0.0.12"}) || in.Err() == nil {
		t.Fatalf("checked %q, %v", seen, in.Err())
	}
	in.Required(false).Validate(nil).SetValue("")
	if in.Err() != nil {
		t.Fatalf("empty and not required: got %v", in.Err())
	}
	in.SetErr(errors.New("in use"))
	if !in.ShowsErr() {
		t.Fatal("SetErr's error must show")
	}
	hs.typed("1") // still incomplete, but no longer what the error was about
	if !errors.Is(in.Err(), ErrIncomplete) {
		t.Fatalf("after an edit: got %v", in.Err())
	}
}

// TestMaskedDays checks that the days follow the month and the year.
func TestMaskedDays(t *testing.T) {
	check := func(mask Mask, value, want string) {
		t.Helper()
		got := ""
		if err := NewMasked(mask).SetValue(value).Err(); err != nil {
			got = err.Error()
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", value, got, want)
		}
	}
	for value, want := range map[string]string{
		"2026-02-29": "day must be 01–28",
		"2024-02-29": "",
		"2026-11-31": "day must be 01–30",
		"2026-13-01": "month must be 01–12",
		"0000-01-01": "year must be 0001–9999",
	} {
		check(DateMask(), value, want)
	}
	check(TimeMask("02/01/2006"), "29/02/2026", "day must be 01–28")
	check(TimeMask("02 Jan 2006"), "31 Nov 2026", "day must be 01–30")
	check(TimeMask("2 January 06"), "29 February 25", "day must be 1–28")
	check(TimeMask("2 January 06"), "29 February 24", "")
	check(TimeMask("02 Jan"), "29 Feb", "")
	check(TimeMask("03:04 PM"), "14:30 PM", "hour must be 01–12")
	check(TimeMask("-07:00"), "+15:00", "offset hours must be 00–14")
	check(IPv4PortMask(), "10.0.4.12:70000", "port must be 1–65535")
}

func TestMaskedUndo(t *testing.T) {
	hs := newMaskedHarness(t, NewMasked(DateMask()))
	hs.typed("20261128")
	hs.send(ctrlZ)
	hs.want(" 2026-11-_d")
	hs.send(ctrlZ)
	hs.want(" 2026-_m-dd")
	hs.send(ctrlY, ctrlY)
	hs.wantValue("2026-11-28")
	hs.send(end, up, up, up, ctrlZ) // steps are undone together
	hs.wantValue("2026-11-28")
	hs.send(tea.PasteMsg{Content: "2020-01-01"}, ctrlZ)
	hs.wantValue("2026-11-28")
	hs.in.SetValue("2020-01-01")
	if _, used := hs.in.HandleKey(ctrlZ, nil); used {
		t.Fatal("SetValue must clear the history")
	}
}

func TestMaskedMouse(t *testing.T) {
	var focus bloom.Focus
	in := NewMasked(DateMask()).SetID("date").FocusFrom(&focus).SetValue("2026-11-28").Clearable(true)
	hs := newMaskedHarness(t, in, bloom.WithFocus(&focus))
	hs.want(" 2026-11-28                 ×")
	hs.r.ClickAt(7, 0) // over the second 1 of the month, after one cell of padding
	hs.draw()
	hs.want(" 2026-_1-28                 ×")
	hs.typed("12")
	hs.wantValue("2026-12-28")
	hs.r.ClickAt(17, 0) // past the end
	hs.draw()
	hs.want(" 2026-12-_8                 ×")
	hs.send(tea.MouseClickMsg{X: 17, Y: 0, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: 17, Y: 0, Button: tea.MouseLeft})

	// Text that's selected can be copied, and typing replaces its segments.
	drag := func(from, to int) {
		hs.send(
			tea.MouseClickMsg{X: from, Y: 0, Button: tea.MouseLeft},
			tea.MouseMotionMsg{X: to, Y: 0, Button: tea.MouseLeft},
			tea.MouseReleaseMsg{X: to, Y: 0, Button: tea.MouseLeft},
		)
	}
	drag(6, 12)
	if got, _ := hs.r.Selection(); got != "12-28" {
		t.Fatalf("selected %q", got)
	}
	hs.typed("1")
	hs.want(" 2026-1_-dd                 ×")
	hs.typed("128")
	hs.send(altA)
	if got, _ := hs.r.Selection(); got != "2026-11-28" {
		t.Fatalf("selected %q", got)
	}
	hs.send(backspace)
	hs.want(" _yyy-mm-dd")
	hs.send(ctrlZ)
	hs.wantValue("2026-11-28")
	drag(6, 7)
	hs.send(ctrlU) // deletes only what's selected
	hs.want(" 2026-_m-28                 ×")
	hs.send(ctrlZ)
	hs.wantValue("2026-11-28")
	hs.r.ClickAt(28, 0)
	hs.draw()
	hs.want(" _yyy-mm-dd")
}

// TestMaskedSuffix checks that a click on the suffix runs OnSuffix, and that one on
// the value doesn't.
func TestMaskedSuffix(t *testing.T) {
	var focus bloom.Focus
	ran := 0
	in := NewMasked(DateMask()).SetID("date").FocusFrom(&focus).SetValue("2026-11-28").
		Suffix("▦").OnSuffix(func() tea.Cmd { ran++; return nil })
	hs := newMaskedHarness(t, in, bloom.WithFocus(&focus))
	hs.want(" 2026-11-28                 ▦")
	click := func(x int) {
		hs.send(tea.MouseClickMsg{X: x, Y: 0, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Y: 0, Button: tea.MouseLeft})
	}
	click(7)
	if ran != 0 {
		t.Fatal("a click on the value ran OnSuffix")
	}
	focus.Clear()
	click(28)
	if ran != 1 || !focus.Is("date") {
		t.Fatalf("ran %d times, the focus is on %q", ran, focus.Current())
	}
	in.Disabled(true)
	hs.draw()
	click(28)
	if ran != 1 {
		t.Fatal("OnSuffix ran in a disabled input")
	}
}

// TestMaskedFocus checks that leaving the input tidies what's typed, and that
// coming back starts from the first segment.
func TestMaskedFocus(t *testing.T) {
	var focus bloom.Focus
	in := NewMasked(DateMask()).SetID("date").FocusFrom(&focus)
	focus.Set("date")
	hs := newMaskedHarness(t, in, bloom.WithFocus(&focus))
	hs.typed("2026111")
	hs.want(" 2026-11-1_")
	hs.wantValue("2026-11-01")
	hs.send(home, up)
	focus.Set("elsewhere")
	hs.send(nil)
	focus.Set("date")
	hs.send(up, ctrlZ) // the steps before and after are undone apart
	hs.want(" _027-11-01")
	hs.send(ctrlZ)
	focus.Set("elsewhere")
	hs.send(nil)
	hs.want(" 2026-11-01")
	focus.Set("date")
	hs.draw()
	hs.want(" _026-11-01")
	in.Disabled(true)
	hs.draw()
	hs.typed("1")
	hs.want(" 2026-11-01")
}

func TestMaskedMessages(t *testing.T) {
	in := NewMasked(Template("99")).SetID("n")
	hs := newMaskedHarness(t, in)
	press := func(msg tea.KeyPressMsg) []tea.Msg {
		cmd, _ := hs.r.Key(msg)
		hs.draw()
		return run(cmd)
	}
	one := tea.KeyPressMsg{Code: '1', Text: "1"}
	if got := press(one); len(got) != 1 || got[0] != (ChangeMsg{ID: "n"}) {
		t.Fatalf("a first digit sent %v", got)
	}
	if got := press(one); len(got) != 1 || got[0] != (ChangeMsg{ID: "n", Value: "11"}) {
		t.Fatalf("the last digit sent %v", got)
	}
	if got := press(one); len(got) != 0 {
		t.Fatalf("a digit that doesn't fit sent %v", got)
	}
	if got := press(enter); len(got) != 1 || got[0] != (SubmitMsg{ID: "n", Value: "11"}) {
		t.Fatalf("enter sent %v", got)
	}
}

func TestMaskedNarrow(t *testing.T) {
	in := NewMasked(MACMask()).SetValue("3c:22:fb:00:1a:2b")
	hs := newMaskedHarness(t, in)
	hs.w = 10
	hs.draw()
	hs.want(" _c:22:f")
	hs.send(end)
	hs.typed("2c")
	hs.want(" 0:1a:2c_")
}

// TestMaskedChoices checks what's drawn as a choice is typed and deleted.
func TestMaskedChoices(t *testing.T) {
	hs := newMaskedHarness(t, NewMasked(TimeMask("02 Jan 2006")))
	hs.typed("28j")
	hs.want(" 28 J_n yyyy") // leaving it now gives Jan
	hs.typed("x")           // no month starts with "jx"
	hs.want(" 28 J_n yyyy")
	hs.typed("u")
	hs.want(" 28 Ju_ yyyy")
	hs.send(backspace)
	hs.want(" 28 J_n yyyy")
	hs.typed("ul")
	hs.want(" 28 Jul _yyy")
	hs.send(backspace) // a whole choice is deleted at once
	hs.want(" 28 _mm yyyy")
	hs.typed("n")
	hs.want(" 28 Nov _yyy") // no other month starts with "n"
	hs.typed("ov 2026")
	hs.wantValue("28 Nov 2026")
	hs.send(left)
	hs.typed("d") // replaces the month
	hs.wantValue("28 Dec 2026")
	hs.send(ctrlZ)
	hs.wantValue("28 Nov 2026")

	hs = newMaskedHarness(t, NewMasked(TimeMask("03:04 PM")).SetValue("02:30 PM"))
	hs.send(end)
	hs.typed("a")
	hs.want(" 02:30 AM_")
	hs.typed("p")
	hs.wantValue("02:30 PM")
	hs.send(backspace)
	hs.want(" 02:30 _-")
	hs.typed("5")
	hs.want(" 02:30 _-")

	// One choice can be the start of another, and they can differ in length.
	size := Mask{Segments: []Segment{
		{Slots: SlotDigit, Width: 3, MinWidth: 1, After: " "},
		{Name: "unit", Choices: []string{"B", "K", "KiB", "MiB"}, Default: "B"},
	}}
	for typed, want := range map[string]string{
		"5": "5 B", "5 k": "5 K", "5k": "5 K", "5 ki": "5 KiB", "5 MIB": "5 MiB", "5 kb": "5 B", "5 g": "5 B",
	} {
		in := NewMasked(size)
		newMaskedHarness(t, in).typed(typed)
		if got := in.Value(); got != want {
			t.Errorf("typing %q gave %q, want %q", typed, got, want)
		}
	}
	for pasted, want := range map[string]string{"5kib": "5 KiB", "5 k": "5 K", "12": "12 B", "5 gib": ""} {
		if got := NewMasked(size).SetValue(pasted).Value(); got != want {
			t.Errorf("setting %q gave %q, want %q", pasted, got, want)
		}
	}
}

// TestMaskedReplaceSelection checks that what's typed over a selection goes
// in the first segment selected, whichever one the caret was in.
func TestMaskedReplaceSelection(t *testing.T) {
	hs := newMaskedHarness(t, NewMasked(TimeMask("03:04 PM")).SetValue("02:30 PM"))
	hs.send(end, altA)
	hs.typed("a") // doesn't fit the hour
	hs.wantValue("02:30 PM")
	hs.typed("1145a")
	hs.wantValue("11:45 AM")
	hs.send(altA)
	hs.typed("9")
	hs.send(ctrlZ) // at once, as one edit
	hs.wantValue("11:45 AM")
}

// TestMaskedCorrection checks that a backspace right after the caret moves on
// corrects the segment before, even without literal text between them.
func TestMaskedCorrection(t *testing.T) {
	hs := newMaskedHarness(t, NewMasked(HexColorMask()).SetValue("#ff6f91"))
	hs.typed("0a")
	hs.want(" #0a_f91")
	hs.send(backspace)
	hs.typed("b")
	hs.wantValue("#0b6f91")
}

// TestTimeMask checks that a time in any layout is read back, and that
// a layout that can't be a mask panics.
func TestTimeMask(t *testing.T) {
	at := time.Date(2024, time.February, 29, 0, 5, 9, 0, time.FixedZone("", -(9*3600+30*60)))
	for _, layout := range []string{
		time.DateOnly, time.TimeOnly, time.DateTime, time.Kitchen, time.RFC3339, "02/01/2006", "1/2/06", "2 January 2006",
		"Jan 2006", "02 Jan", "15h04", "03:04:05 pm", "-0700", "Z07", "2006-02-01", "(15:04)",
	} {
		in := NewMasked(TimeMask(layout)).SetValue(at.Format(layout))
		if got := in.Value(); got != at.Format(layout) || in.Err() != nil {
			t.Errorf("%s: got %q, %v", layout, got, in.Err())
		}
		// Every part can be stepped from empty, to a time that can be read.
		in.SetValue("")
		for i := range in.Segments() {
			in.SetActive(i)
			in.HandleKey(up, nil)
		}
		if _, err := time.Parse(layout, in.Value()); err != nil {
			t.Errorf("%s: stepping gave %v", layout, err)
		}
	}
	for _, layout := range []string{
		"", "noon", time.RFC1123, time.ANSIC, "Monday 02", "15:04:05.000", "15:04:05.999", "15:04 MST", "2006-002", "_2 Jan", "-07:00:00",
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%q must panic", layout)
				}
			}()
			TimeMask(layout)
		}()
	}
}

func TestTemplate(t *testing.T) {
	m := Template(`\A-99HH*A(\\)9`)
	var got []string
	for _, s := range m.Segments {
		got = append(got, s.Slots.String()+strings.Repeat("#", s.Width)+s.After)
	}
	if want := []string{"digit##", "hex##", "alnum#", `letter#(\)`, "digit#"}; m.Prefix != "A-" || !slices.Equal(got, want) {
		t.Fatalf("got %q and %q, want %q", m.Prefix, got, want)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("a mask without segments must panic")
		}
	}()
	NewMasked(Template("--"))
}

func TestMaskedSegments(t *testing.T) {
	in := NewMasked(DurationMask()).SetValue("1h5")
	if got := in.Segments(); !slices.Equal(got, []string{"1", "05", ""}) {
		t.Fatalf("got %q", got)
	}
	if d, err := time.ParseDuration(in.Value()); err != nil || d != 65*time.Minute {
		t.Fatalf("got %v, %v", d, err)
	}
	in.SetValue("soon")
	if in.Value() != "" {
		t.Fatalf("a value that doesn't fit left %q", in.Value())
	}
	in.SetActive(9)
	if in.Active() != 2 {
		t.Fatalf("active: %d", in.Active())
	}
	m := DateMask()
	NewMasked(m)
	if m.Segments[0].MinWidth != 0 {
		t.Fatal("the input changed the program's mask")
	}
}

func TestMaskedHandlersDontConflict(t *testing.T) {
	in := NewMasked(DateMask()).Clearable(true)
	if cs := key.HandlerConflicts(in.handlers(func() *bloom.Frame { return nil })...); len(cs) > 0 {
		t.Fatal(cs)
	}
}

// FuzzMasked checks that no input, typed or pasted, leaves a value that isn't
// in the shape of the mask.
func FuzzMasked(f *testing.F) {
	for _, s := range []string{"2026-11-28", "10.0.0.1/24", "1h30m", "3c:22", "(5", "é٣\x1b[", "28 nov 2026", "0230pm-0530", "#f69", ""} {
		f.Add(s, s, uint8(3))
	}
	masks := []Mask{
		DateMask(), IPv4Mask(), CIDRMask(), MACMask(), DurationMask(), Template("(999) AA*-HH"),
		IPv4PortMask(), HexColorMask(), TimeMask("02 January 2006"), TimeMask("2/1/06 3:04PM"), TimeMask(time.RFC3339),
	}
	f.Fuzz(func(t *testing.T, typed, pasted string, moves uint8) {
		for _, mask := range masks {
			in := NewMasked(mask)
			typeIn := func() {
				for _, r := range typed {
					in.HandleKey(tea.KeyPressMsg{Code: r, Text: string(r)}, nil)
				}
			}
			typeIn()
			for _, k := range []tea.KeyPressMsg{left, up, backspace, altA, end, down, del, ctrlZ}[:moves%9] {
				in.HandleKey(k, nil)
			}
			in.Update(tea.PasteMsg{Content: pasted}, nil)
			typeIn()
			v := in.Value()
			if v == "" {
				continue
			}
			if got := NewMasked(mask).SetValue(v).Value(); got != v {
				t.Fatalf("%q is read back as %q", v, got)
			}
		}
	})
}

// TestMaskedStepper checks that the buttons step the segment that keys go to,
// and that a click on one focuses the input.
func TestMaskedStepper(t *testing.T) {
	t.Parallel()

	in := NewMasked(TimeMask("15:04")).Stepper(true).SetValue("14:59")
	in.Blur()
	hs := newMaskedHarness(t, in)
	hs.want(" 14:59                     ▲▼")
	click := func(x int) {
		hs.send(tea.MouseClickMsg{X: x, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Button: tea.MouseLeft})
	}
	click(27)
	hs.wantValue("15:59")
	if !in.Focused() {
		t.Error("a click on a button didn't focus the input")
	}
	hs.send(right)
	click(27)
	hs.wantValue("15:00")
	click(28)
	hs.wantValue("15:59")
	hs.send(ctrlZ, ctrlZ) // the steps of a segment are undone together
	hs.wantValue("14:59")

	in.Disabled(true)
	hs.draw()
	click(27)
	hs.wantValue("14:59")

	// With little room, the buttons go together.
	for width, want := range map[int]string{11: " 14:59  ▲▼", 10: " 14:59"} {
		if got := strings.TrimRight(ansi.Strip(bloom.Render(width, 1, in)), " "); got != want {
			t.Errorf("%d cells wide, it draws %q, want %q", width, got, want)
		}
	}
}

func TestMaskedSetMask(t *testing.T) {
	t.Parallel()

	in := NewMasked(TimeMask("15:04:05")).SetValue("14:30:10")
	hs := newMaskedHarness(t, in)
	hs.send(right, right)
	in.SetMask(TimeMask("03:04 PM"))
	hs.draw()
	hs.want(" _h:mm --")
	hs.send(ctrlZ) // the history is of the other mask
	hs.wantValue("")
	hs.typed("230p")
	hs.wantValue("02:30 PM")
}
