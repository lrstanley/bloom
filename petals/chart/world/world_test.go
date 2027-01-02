// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	tea "charm.land/bubbletea/v2"
)

func TestAtlas(t *testing.T) {
	t.Parallel()
	a := earth()
	for name, c := range map[string]struct {
		lat, lon float64
		code     string
	}{
		"Amsterdam": {52.37, 4.9, "NL"}, "Denver": {39.7, -105, "US"}, "Anchorage": {61.2, -149.5, "US"},
		"Nairobi": {-1.3, 36.8, "KE"}, "Chukotka, past the date line": {66, -172, "RU"}, "around twice": {48.8, 2.3 + 360, "FR"},
		"Atlantic": {30, -40, ""}, "Lake Superior": {47.7, -87.5, ""}, "South Pole": {-90, 0, "AQ"}, "North Pole": {90, 180, ""},
	} {
		got := ""
		if id := a.at(c.lat, c.lon); id >= firstLand {
			got = a.lands[id-firstLand].Code
		}
		if got != c.code {
			t.Errorf("%s is in %q, want %q", name, got, c.code)
		}
	}
	seen := map[uint8]bool{}
	for _, id := range a.grid {
		seen[id] = true
	}
	for i, l := range a.lands {
		if len(l.Code) != 2 || len(l.Code3) != 3 || l.Name == "" || strings.Contains(l.Name, ".") || !l.Center.finite() {
			t.Errorf("odd country: %+v", l)
		}
		// One that shares its cell with another has a dot once it has a value.
		if l.north > l.south+0.3 && !seen[uint8(i+firstLand)] { //nolint:gosec // there are fewer than 254.
			t.Errorf("%s isn't on the map", l.Name)
		}
	}
	if n := len(Countries()); n < 240 || n > 253 {
		t.Errorf("there are %d countries", n)
	}
}

func TestFind(t *testing.T) {
	t.Parallel()
	for _, code := range []string{"nl", "NLD", " Nl "} {
		if got, ok := Find(code); !ok || got.Name != "Netherlands" || got.Code != "NL" {
			t.Errorf("%q is %+v, %v", code, got, ok)
		}
	}
	if got, ok := Find("zz"); ok {
		t.Errorf("zz is %+v", got)
	}
}

// What's at a place is where that is, and the other way around, wherever the map is.
func TestLens(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, v := range []view{{Point{0, 0}, 1}, {Point{50, 170}, 1}, {Point{-30, -100}, 3}, {Point{80, 10}, 2}} {
			l := newLens(look, v, 240, 80, 2, 2)
			l = newLens(look, l.fit(v), 240, 80, 2, 2)
			n := 0
			for y := 2.5; y < 80; y += 7 {
				for x := 2.5; x < 240; x += 7 {
					p, near, ok := l.from(x, y)
					if !ok || look == Globe && near < 0.1 {
						continue
					}
					n++
					gx, gy, ok := l.to(p, 0)
					if !ok || math.Hypot(gx-x, gy-y) > 1e-6 {
						t.Errorf("%s at %v: %v,%v is %v, which is at %v,%v", look, v, x, y, p, gx, gy)
					}
				}
			}
			if n < 50 {
				t.Errorf("%s at %v: only %d are on the earth", look, v, n)
			}
			if _, _, ok := l.to(Point{-l.view.Lat, l.view.Lon + 180}, 0); ok && look == Globe {
				t.Errorf("%v: the other side shows", v)
			}
		}
	}
}

func TestSun(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		at       time.Time
		lat, lon float64
	}{
		"equinox":        {time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC), 0, 1.9},
		"june":           {time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC), 23.4, 0.5},
		"december":       {time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC), -23.4, -90.5},
		"early november": {time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC), -15, -4.1},
	} {
		if got := sun(c.at); math.Abs(got.Lat-c.lat) > 0.6 || math.Abs(wrap(got.Lon-c.lon)) > 0.6 {
			t.Errorf("%s: the sun is over %v, want %v, %v", name, got, c.lat, c.lon)
		}
	}
}

func TestWay(t *testing.T) {
	t.Parallel()
	w := newWay(virginia, frankfurt)
	if got := w.at(0); angle(got, virginia) > 1e-6 {
		t.Errorf("it starts at %v", got)
	}
	if got := w.at(1); angle(got, frankfurt) > 1e-6 {
		t.Errorf("it ends at %v", got)
	}
	// The shortest way is over the north of the Atlantic.
	if got := w.at(0.5); got.Lat < 52 {
		t.Errorf("halfway it's at %v", got)
	}
	same := newWay(sydney, sydney)
	if got := same.at(0.3); angle(got, sydney) > 1e-4 {
		t.Errorf("without a way, it's at %v", got)
	}
}

func TestValues(t *testing.T) {
	t.Parallel()
	m := New(Country{Code: "us", Value: 10}, Country{Code: "DEU", Value: 5, Name: "Deutsch\nland"}, Country{Code: "nope", Value: 900},
		Country{Code: "FR", Value: math.NaN()}, Country{Code: "GB", Value: math.NaN(), Tone: style.Danger})
	if got := len(m.ranked); got != 3 {
		t.Errorf("%d have something to show", got)
	}
	for v, want := range map[float64]float64{0: 0, 5: 0.5, 10: 1, 40: 1, -3: 0} {
		if got := m.along(v); math.Abs(got-want) > 1e-9 {
			t.Errorf("%v is at %v, want %v", v, got, want)
		}
	}
	m.SetCursor("de").Focus()
	if s, ok := m.Pointed(); !ok || s.Country.Name != "Deutsch␊land" || s.Country.Code != "DE" || s.Country.Value != 5 {
		t.Errorf("pointed at %+v", s)
	}
	m.SetCursor("fr")
	if s, _ := m.Pointed(); s.Country.Name != "France" || !math.IsNaN(s.Country.Value) {
		t.Errorf("pointed at %+v", s)
	}

	// Zero is in the middle once some are below it.
	m.SetCountries(Country{Code: "us", Value: 10}, Country{Code: "DE", Value: -40})
	for v, want := range map[float64]float64{-40: 0, 0: 0.5, 20: 0.75, -20: 0.25} {
		if got := m.along(v); math.Abs(got-want) > 1e-9 {
			t.Errorf("signed: %v is at %v, want %v", v, got, want)
		}
	}
	m.Scale(chart.Linear().Range(-40, 10))
	if got := m.along(5); math.Abs(got-0.75) > 1e-9 {
		t.Errorf("with a range, 5 is at %v", got)
	}
	m.SetCountries(Country{Code: "us", Value: 1000}, Country{Code: "DE", Value: 0}).Scale(chart.Log().Range(1, 1e6))
	if got := m.along(1000); math.Abs(got-0.5) > 1e-9 || m.along(0) != 0 {
		t.Errorf("log: 1000 is at %v, and 0 at %v", got, m.along(0))
	}
	m.Scale(chart.Linear()).SetCountries()
	if m.along(3) < 0 {
		t.Error("nothing has no scale")
	}
}

func TestKeys(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		p := dark(120, 40, users()...)
		p.m.Look(look)
		p.draw()
		got := []string{}
		for _, k := range []string{"right", "right", "down", "up", "left", "home", ".", ".", ",", "end", "esc"} {
			p.key(k)
			got = append(got, p.pointed())
		}
		if want := "US ES NG DE NL US IN BR IN NZ none"; strings.Join(got, " ") != want {
			t.Errorf("%s: went to %v, want %s", look, got, want)
		}
		if len(p.moved) < 9 {
			t.Errorf("told of %d moves", len(p.moved))
		}
		p.key("home", "enter")
		if len(p.activated) != 1 || p.activated[0].Country.Code != "US" || p.activated[0].ID != p.m.ID() {
			t.Errorf("opened %+v", p.activated)
		}
	}
}

// Each way goes that way, and the keys get to everything.
func TestSteps(t *testing.T) {
	t.Parallel()
	p := dark(120, 40, users()...)
	places, _ := regions()
	p.m.SetPlaces(places...)
	p.draw()
	seen := map[string]bool{}
	var visit func()
	visit = func() {
		if seen[p.pointed()] {
			return
		}
		seen[p.pointed()] = true
		at := p.m.aim
		for _, way := range []struct{ right, up float64 }{{-1, 0}, {1, 0}, {0, 1}, {0, -1}} {
			p.m.aim = at
			from := p.m.spotOf(p.m.pointed())
			p.m.step(way.right, way.up)
			to := p.m.spotOf(p.m.pointed())
			if x, y := wrap(to.Lon-from.Lon), to.Lat-from.Lat; to != from && x*way.right+y*way.up <= 0 {
				t.Errorf("%v from %v goes to %v", way, from, to)
			}
			visit()
		}
	}
	p.key("home")
	visit()
	if want := len(users()) + len(places); len(seen) < want {
		t.Errorf("the keys get to %d of %d", len(seen), want)
	}
	// Without values or places, they go to all countries.
	p = dark(120, 40)
	p.draw()
	p.key("right", "right")
	if p.pointed() == "none" {
		t.Error("the keys go nowhere")
	}
}

func TestPointer(t *testing.T) {
	t.Parallel()
	p := dark(120, 30, users()...)
	places, _ := regions()
	p.m.SetPlaces(places...)
	p.draw()
	at := func(pt Point) (int, int) {
		l := p.m.lensAt(p.now)
		x, y, _ := l.to(pt, 0)
		return int(x / l.x), int(y / l.y / 2)
	}
	x, y := at(Point{-14, -56})
	p.mouse(x, y, moveTo)
	if p.pointed() != "BR" || !strings.Contains(plain(p.draw()), "Brazil") {
		t.Errorf("pointed at %s:\n%s", p.pointed(), plain(p.draw()))
	}
	p.mouse(x, y, down, up)
	if len(p.activated) != 1 || p.activated[0].Country.Code != "BR" || p.activated[0].AtPlace {
		t.Errorf("opened %+v", p.activated)
	}
	x, y = at(frankfurt)
	p.mouse(x, y, moveTo)
	if got := plain(p.draw()); p.pointed() != "fra" || !strings.Contains(got, "12ms") || !strings.Contains(got, "Germany") {
		t.Errorf("pointed at %s:\n%s", p.pointed(), got)
	}
	x, y = at(Point{30, -40}) // at sea
	p.mouse(x, y, moveTo)
	if p.pointed() != "none" {
		t.Errorf("at sea, it's pointed at %s", p.pointed())
	}
	// The sea leaves the cursor of the keys alone.
	p.key("home")
	p.mouse(x, y, moveTo)
	if p.pointed() != "US" {
		t.Errorf("the pointer took the cursor away: %s", p.pointed())
	}
}

func TestZoom(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		p := dark(120, 40, users()...)
		p.m.Look(look).ZoomTo(Point{40, 10}, 2)
		p.draw()
		l := p.m.lensAt(p.now)
		x, y, _ := l.to(Point{47, 3}, 0)
		cx, cy := int(x/l.x), int(y/l.y/2)
		before, _, _ := l.from((float64(cx)+0.5)*l.x, (float64(cy)+0.5)*2*l.y)
		p.mouse(cx, cy, wheelUp)
		p.mouse(cx, cy, wheelUp)
		l = p.m.lensAt(p.now)
		after, _, _ := l.from((float64(cx)+0.5)*l.x, (float64(cy)+0.5)*2*l.y)
		if angle(before, after) > 1 || math.Abs(l.view.zoom-min(2*zoomStep*zoomStep, l.most())) > 1e-6 {
			t.Errorf("%s: what's under the pointer went from %v to %v, at %v", look, before, after, l.view.zoom)
		}
		for range 40 {
			p.mouse(cx, cy, wheelUp)
		}
		if _, times := p.m.Zoomed(); times < 3 || times > 40 {
			t.Errorf("%s: it zooms up to %v times", look, times)
		}
		p.key("0")
		if _, times := p.m.Zoomed(); times != 1 {
			t.Errorf("%s: 0 is %v times", look, times)
		}
	}
}

func TestDrag(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		p := dark(120, 40, users()...)
		p.m.Look(look)
		p.draw()
		move := func(x int) func(tea.Mouse) tea.MouseMsg {
			return func(m tea.Mouse) tea.MouseMsg { m.X = x; return tea.MouseMotionMsg(m) }
		}
		p.mouse(60, 20, down, move(66), move(70))
		if c, _ := p.m.Zoomed(); c.Lon > -10 {
			t.Errorf("%s: dragged 10 cells to the right, it's at %v", look, c)
		}
		p.ui.View(p.m).OnMouse(tea.MouseReleaseMsg{X: 70, Y: 20, Button: tea.MouseLeft})
		if len(p.activated) > 0 {
			t.Errorf("%s: a drag opened %+v", look, p.activated)
		}
		// Shift and the arrows go back.
		c, _ := p.m.Zoomed()
		p.key("shift+right")
		if now, _ := p.m.Zoomed(); now.Lon <= c.Lon {
			t.Errorf("%s: east goes from %v to %v", look, c, now)
		}
	}
}

// What the pointer grabs stays under it, wherever on the globe that is.
func TestDragHolds(t *testing.T) {
	t.Parallel()
	for _, zoom := range []float64{1, 1.7, 4} {
		p := dark(120, 40, users()...)
		p.m.Look(Globe).ZoomTo(Point{30, 15}, zoom)
		p.draw()
		under := func(x, y int) Point {
			l := p.m.lensAt(p.now)
			at, _, ok := l.from((float64(x)+0.5)*l.x, (float64(y)+0.5)*2*l.y)
			if !ok {
				t.Fatalf("there's nothing at %d, %d", x, y)
			}
			return at
		}
		x, y := 60, 20
		p.mouse(x, y, down)
		grabbed := under(x, y)
		for _, to := range [][2]int{{70, 20}, {74, 14}, {48, 13}, {46, 26}, {62, 28}} {
			p.mouse(to[0], to[1], func(m tea.Mouse) tea.MouseMsg { return tea.MouseMotionMsg(m) })
			if at := under(to[0], to[1]); angle(at, grabbed) > 0.1 {
				t.Errorf("at %v times, %v is at %v, and not %v", zoom, to, at, grabbed)
			}
		}
		// Beside the globe, it goes on turning.
		if zoom == 1 {
			p.mouse(110, 28, func(m tea.Mouse) tea.MouseMsg { return tea.MouseMotionMsg(m) })
			before, _ := p.m.Zoomed()
			p.mouse(118, 28, func(m tea.Mouse) tea.MouseMsg { return tea.MouseMotionMsg(m) })
			if c, _ := p.m.Zoomed(); wrap(c.Lon-before.Lon) > -5 {
				t.Errorf("beside the globe, a drag goes from %v to %v", before, c)
			}
		}
	}
}

// However many times the pointer moves within a frame, the map is only worked out once.
func TestDragPace(t *testing.T) {
	t.Parallel()
	p := dark(120, 40, users()...)
	p.m.Look(Globe)
	p.draw()
	p.mouse(60, 20, down)
	drag := func(x int) tea.Cmd {
		cmd := p.ui.View(p.m).OnMouse(tea.MouseMotionMsg{X: x, Y: 20, Button: tea.MouseLeft})
		p.draw()
		return cmd
	}
	drag(61)
	first, asked := p.m.buf.had, 0
	for x := 62; x < 72; x++ {
		p.now = p.now.Add(time.Millisecond)
		if drag(x) != nil {
			asked++
		}
		if p.m.buf.had != first {
			t.Fatalf("it's drawn anew for column %d", x)
		}
	}
	if asked == 0 {
		t.Error("nothing draws where it ends up")
	}
	p.after(dragFrame)
	if now := p.m.buf.had.view; now != p.m.view || now == first.view {
		t.Errorf("a frame later, it's at %v, and not %v", now, p.m.view)
	}
}

func TestArctan(t *testing.T) {
	t.Parallel()
	for i := range 3600 {
		y, x := math.Sincos(float64(i) * degree / 10)
		if got, want := arctan(y, x), math.Atan2(y, x); math.Abs(got-want) > 0.001*degree {
			t.Fatalf("at %v, %v it's %v, and not %v", y, x, got, want)
		}
	}
	if arctan(0, 0) != 0 {
		t.Error("nothing has a direction")
	}
}

// It flies there over some time, unless nothing may move.
func TestFly(t *testing.T) {
	t.Parallel()
	p := dark(120, 40, users()...)
	p.draw()
	if cmd := p.m.Show("FR", "de", "IT", "nope"); cmd == nil {
		t.Error("no frames are drawn")
	}
	if l := p.m.lensAt(p.now); l.view.zoom != 1 {
		t.Errorf("it starts at %v", l.view)
	}
	p.after(100 * time.Millisecond)
	if l := p.m.lensAt(p.now); l.view.zoom <= 1 || l.view == p.m.view {
		t.Errorf("on the way, it's at %v", l.view)
	}
	p.settle()
	l := p.m.lensAt(p.now)
	for _, code := range []string{"FR", "DE", "IT"} {
		i := earth().find(code)
		if x, y, ok := l.to(earth().lands[i].Center, 0); !ok || !l.inside(x, y, 1) {
			t.Errorf("%s isn't in sight", code)
		}
	}
	if x, y, _ := l.to(sydney, 0); l.inside(x, y, 0) || l.view.zoom < 3 {
		t.Errorf("it shows all of the earth, at %v", l.view)
	}
	p.m.Show()
	p.settle()
	if _, times := p.m.Zoomed(); times != 1 {
		t.Errorf("nothing in particular is %v times", times)
	}

	// Across the date line, it takes the short way.
	p.m.Look(Globe).ZoomTo(Point{0, 170}, 1)
	p.m.FlyTo(Point{0, -170}, 1)
	p.after(100 * time.Millisecond)
	if l = p.m.lensAt(p.now); math.Abs(l.view.Lon) < 169 {
		t.Errorf("it goes by way of %v", l.view)
	}

	still := newPage(terminal{style.New(style.Derive(style.Colors{}, style.DepthTrue), style.WithMotion(anim.Reduced)), 0}, 80, 20)
	still.draw()
	if cmd := still.m.FlyTo(sydney, 3); cmd != nil {
		t.Error("it moves")
	}
	if c, times := still.m.Zoomed(); math.Abs(c.Lon-sydney.Lon) > 1e-9 || times != 3 {
		t.Errorf("it's at %v, %v times", c, times)
	}
	if still.m.Send(Arc{From: sydney, To: singapore}) == nil || len(still.m.sent) != 0 || len(still.m.pings) != 1 || !still.m.pings[0].still {
		t.Error("what happens doesn't show")
	}
}

// Frames are only asked for once, and never left out for some that aren't on their way.
func TestFrames(t *testing.T) {
	t.Parallel()
	count := func(cmd tea.Cmd) int {
		if cmd == nil {
			return 0
		}
		if all, ok := cmd().(tea.BatchMsg); ok {
			return len(all)
		}
		return 1
	}
	p := dark(120, 40, users()...)
	p.m.Look(Globe)
	p.draw()
	first := count(p.m.Send(Arc{From: sydney, To: frankfurt}))
	p.now = p.now.Add(50 * time.Millisecond)
	if more := count(p.m.Send(Arc{From: sydney, To: virginia})); first < 20 || more > 6 {
		t.Errorf("there are %d frames for the first light, and %d for one right after it", first, more)
	}
	p.m.ZoomTo(frankfurt, 6)
	p.m.Send(Arc{From: sydney, To: virginia})
	p.m.FlyTo(sydney, 6)
	if p.m.travel.out == 0 {
		t.Error("a flight doesn't zoom out while there's a light on its way")
	}
	p.now = p.now.Add(time.Hour)
	p.m.SetCursor("AU")
	if count(p.m.FlyTo(frankfurt, 2)) < 10 {
		t.Error("nothing draws the flight after the cursor moved")
	}
}

func TestPing(t *testing.T) {
	t.Parallel()
	p := plainPage(100, 30)
	still := p.draw()
	if p.m.Ping(Point{20, -40}, style.Danger) == nil || p.m.Ping(Point{math.NaN(), 0}, style.Danger) != nil {
		t.Error("the frames aren't right")
	}
	if got := p.after(400 * time.Millisecond); got == still {
		t.Error("the ping doesn't show")
	}
	if got := p.settle(); got != still {
		t.Errorf("the ping stays:\n%s", plain(got))
	}
	p.m.Send(Arc{From: virginia, To: frankfurt})
	if got := p.after(600 * time.Millisecond); got == still {
		t.Error("the light doesn't show")
	}
	if got := p.settle(); got != still {
		t.Error("the light stays")
	}
	for range 50 { // what's over doesn't pile up
		p.m.Send(Arc{From: virginia, To: frankfurt})
		p.settle()
	}
	if len(p.m.sent) > 1 || len(p.m.pings) > 1 {
		t.Errorf("%d and %d are kept", len(p.m.sent), len(p.m.pings))
	}
}

// A country that's too small to see shows if it has a value, and can be pointed at.
func TestSmall(t *testing.T) {
	t.Parallel()
	p := plainPage(80, 20, Country{Code: "SG", Value: 3}, Country{Code: "MT", Value: 2}, Country{Code: "GI", Value: 1}, Country{Code: "TV", Value: 2})
	p.m.Legend(false)
	got := plain(p.draw())
	if n := strings.Count(got, "█") + strings.Count(got, "▓") + strings.Count(got, "▒"); n != 4 {
		t.Errorf("%d of 4 show:\n%s", n, got)
	}
}

func TestNight(t *testing.T) {
	t.Parallel()
	p := dark(120, 30, users()...)
	day := p.draw()
	p.m.Night(time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC))
	if p.draw() == day {
		t.Error("it's never night")
	}
	l := p.m.lensAt(p.now)
	for name, c := range map[string]struct {
		at   Point
		dark bool
	}{"London": {Point{51, 0}, false}, "Sydney": {sydney, true}, "Denver": {Point{39, -105}, false}} {
		x, y, _ := l.to(c.at, 0)
		if got := p.m.buf.painter.dark(int(x), int(y)) > steps/2; got != c.dark && name != "Denver" {
			t.Errorf("%s is dark: %v", name, got)
		}
	}
	p.m.Night(time.Time{})
	if p.draw() != day {
		t.Error("the night stays")
	}
}

func TestLabels(t *testing.T) {
	t.Parallel()
	p := plainPage(100, 30)
	p.m.SetPlaces(Place{Point: frankfurt, Text: "Frankfurt"}, Place{Point: Point{50.5, 9}, Text: "Kassel"}, Place{Point: Point{50.2, 8.9}, Text: "Hanau"}, Place{Point: Point{-36.8, 174.7}, Text: "Auckland"})
	got := plain(p.draw())
	if !strings.Contains(got, "●·Frankfurt") || !strings.Contains(got, "Kassel·●") || strings.Contains(got, "Hanau") {
		t.Errorf("the first isn't beside its mark, or the others are over it:\n%s", got)
	}
	if !strings.Contains(got, "Auckland ●") {
		t.Errorf("without room at the right, it isn't at the left:\n%s", got)
	}
	p.m.ShowLabels(false)
	if got = plain(p.draw()); strings.Contains(got, "Frankfurt") {
		t.Errorf("the labels stay:\n%s", got)
	}
}

func TestTip(t *testing.T) {
	t.Parallel()
	p := dark(100, 30, users()...)
	p.m.Format(func(v float64) string { return fmt.Sprintf("%.0f users", v) })
	p.draw()
	p.key("home")
	if got := plain(p.draw()); !strings.Contains(got, "United States") || !strings.Contains(got, "4200 users") {
		t.Errorf("the box isn't there:\n%s", got)
	}
	p.m.SetCursor("CN").EmptyText("nobody")
	if got := plain(p.draw()); !strings.Contains(got, "China") || !strings.Contains(got, "nobody") {
		t.Errorf("the box isn't there:\n%s", got)
	}
	p.m.Tip(func(s Spot) bloom.Child { return bloom.Text("about " + s.Country.Code) })
	if got := plain(p.draw()); !strings.Contains(got, "about CN") {
		t.Errorf("the box isn't there:\n%s", got)
	}
	p.m.Tip(func(Spot) bloom.Child { return nil })
	if got := plain(p.draw()); strings.Contains(got, "CN") {
		t.Errorf("the box stays:\n%s", got)
	}
}

// Everything works in any room, with odd values.
func TestOdd(t *testing.T) {
	t.Parallel()
	for _, look := range append(Looks(), Look(7)) {
		for _, marker := range chart.Markers() {
			for _, size := range [][2]int{{80, 20}, {1, 1}, {3, 2}, {200, 1}, {2, 50}, {40, 9}} {
				p := dark(size[0], size[1], Country{Code: "US", Value: math.Inf(1)}, Country{Code: "DE", Value: -1e300}, Country{Code: "DE", Value: 1e300})
				p.m.Look(look).Marker(marker).Night(p.now).Caption("a\nb").
					SetPlaces(Place{Point: Point{200, 900}, Text: "far"}, Place{Point: Point{math.NaN(), 0}}).
					SetArcs(Arc{From: Point{90, 0}, To: Point{-90, 0}}, Arc{From: sydney, To: sydney}, Arc{To: Point{math.Inf(1), 0}})
				p.m.ZoomTo(Point{math.NaN(), 0}, 2).ZoomTo(Point{5, 5}, math.Inf(1)).SetCursor("nope")
				p.draw()
				p.key("up", "left", "shift+left", "+", "-", ".", "enter", "0")
				p.mouse(size[0]/2, size[1]/2, moveTo, down, up, wheelUp)
				p.m.Show("FJ", "RU")
				p.m.Send(Arc{From: sydney, To: virginia})
				p.after(300 * time.Millisecond)
				p.settle()
				if c, times := p.m.Zoomed(); math.IsNaN(c.Lat+c.Lon+times) || math.IsInf(times, 0) {
					t.Errorf("%s %s %v: it's at %v, %v", look, marker, size, c, times)
				}
			}
		}
	}
	if Look(7).String() != "look(7)" || Globe.String() != "globe" {
		t.Error("the names aren't right")
	}
}

func TestFocus(t *testing.T) {
	t.Parallel()
	p := dark(80, 20, users()...)
	p.draw()
	p.key("home")
	p.m.Blur()
	if p.pointed() != "none" || p.m.Focused() {
		t.Error("the cursor shows without the focus")
	}
	if _, used := p.m.HandleKey(tea.KeyPressMsg{Code: tea.KeyRight}); used {
		t.Error("it takes keys without the focus")
	}
	p.m.Focus()
	if p.pointed() != "US" {
		t.Errorf("with the focus again, it's at %s", p.pointed())
	}
	// What the program points at shows either way, and the keys go on from there.
	p.m.Blur()
	p.m.SetCursor("jp")
	if p.pointed() != "JP" {
		t.Errorf("the program points at %s", p.pointed())
	}
	p.m.Focus()
	p.key("left")
	if p.pointed() != "KR" {
		t.Errorf("left of Japan is %s", p.pointed())
	}
}
