// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package form

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/control/datetime"
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type level string

// bound is a row bound to a new variable of start's type, and the variable.
func bound(row *Row, start any) (*Form, reflect.Value) {
	v := reflect.New(reflect.TypeOf(start))
	v.Elem().Set(reflect.ValueOf(start))
	return New(row.Bind(v.Interface())), v.Elem()
}

// Every petal binds to a variable of its own type, or of one that converts to it.
// The value goes both ways, and Reset puts it back.
func TestBind(t *testing.T) {
	t.Parallel()

	day := datetime.NewDate(2026, time.November, 10)
	ab := []dropdown.Option[string]{{Value: "a"}, {Value: "b"}}
	text, area, secret, number, slider := input.NewText(), input.NewArea(), input.NewSecret(), input.NewNumber(), control.NewSlider()
	rating := control.NewRating().Half(true)
	named, signed, span, toggle := input.NewText(), input.NewNumber(), control.NewRange(), control.NewSwitch("")
	choice := control.NewChoice(control.Option[string]{Value: "a"}, control.Option[string]{Value: "b"})
	sel, combo, tags := dropdown.New(ab...), dropdown.NewCombo(ab...), dropdown.NewTags()
	multi := dropdown.NewMultiSelect(ab...)
	date, days := datetime.NewPicker(nil), datetime.NewPicker(datetime.NewRangeCalendar())

	for name, tt := range map[string]struct {
		row   *Row
		start any
		edit  func()
		want  any
	}{
		"text":   {Field("x", text), "one", func() { text.SetValue("two") }, "two"},
		"named":  {Field("x", named), level("one"), func() { named.SetValue("two") }, level("two")},
		"area":   {Field("x", area), "a\nb", func() { area.SetValue("c") }, "c"},
		"secret": {Field("x", secret), "one", func() { secret.SetValue("two") }, "two"},
		"uint16": {Field("x", number), uint16(80), func() { number.SetValue(65535) }, uint16(65535)},
		"int8":   {Field("x", signed), int8(4), func() { signed.SetValue(-3) }, int8(-3)},
		"slider": {Field("x", slider), float32(10), func() { slider.SetValue(40) }, float32(40)},
		"rating": {Field("x", rating), 3.5, func() { rating.SetValue(4) }, 4.0},
		"range":  {Field("x", span), [2]float64{10, 20}, func() { span.SetRange(20, 70) }, [2]float64{20, 70}},
		"toggle": {Field("x", toggle), true, func() { toggle.SetChecked(false) }, false},
		"choice": {Field("x", choice), "b", func() { choice.SetValue("a") }, "a"},
		"select": {Field("x", sel), "b", func() { sel.Clear() }, ""},
		"combo":  {Field("x", combo), "b", func() { combo.SetValue("a") }, "a"},
		"tags":   {Field("x", tags), []string{"a", "b"}, func() { tags.SetValue([]string{"a"}) }, []string{"a"}},
		"multi":  {Field("x", multi), []string{"a", "b"}, func() { multi.SetValue([]string{"b"}) }, []string{"b"}},
		"date":   {Field("x", date), day, func() { date.SetDate(day.AddDays(1)) }, day.AddDays(1)},
		"dates": {
			Field("x", days), datetime.NewRange(day, day.AddDays(3)),
			func() { days.SetRange(datetime.NewRange(day, day)) }, datetime.NewRange(day, day),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			m, v := bound(tt.row, tt.start)
			m.Update(nil, nil)
			if got := v.Interface(); !reflect.DeepEqual(got, tt.start) || m.Dirty() {
				t.Fatalf("starts as %v, dirty %v; want %v", got, m.Dirty(), tt.start)
			}
			tt.edit()
			m.Update(nil, nil)
			if got := v.Interface(); !reflect.DeepEqual(got, tt.want) || !m.Dirty() {
				t.Fatalf("after an edit, the variable is %v, dirty %v; want %v", got, m.Dirty(), tt.want)
			}
			m.Reset()
			m.Update(nil, nil)
			if got := v.Interface(); !reflect.DeepEqual(got, tt.start) || m.Dirty() {
				t.Fatalf("after Reset, the variable is %v, dirty %v; want %v", got, m.Dirty(), tt.start)
			}
		})
	}
}

// A default can be set in the control or in the variable.
func TestBindDefault(t *testing.T) {
	t.Parallel()

	var port int
	region := "b"
	New(
		Field("Port", input.NewNumber().SetValue(8080)).Bind(&port),
		Field("Region", dropdown.New(dropdown.Option[string]{Value: "a"}, dropdown.Option[string]{Value: "b"})).Bind(&region),
	)
	if port != 8080 || region != "b" {
		t.Errorf("port %d and region %q, want 8080 and b", port, region)
	}
}

func TestBindPanics(t *testing.T) {
	t.Parallel()

	var n int
	for want, bind := range map[string]func(){
		`field "Name": Bind needs a pointer to a variable, not string`: func() { Field("Name", input.NewText()).Bind("x") },
		`field "Name": Bind needs a *string for a *input.Text`:         func() { Field("Name", input.NewText()).Bind(&n) },
		`field "Go": *control.Button has no value to bind`:             func() { Field("Go", control.NewButton("go")).Bind(&n) },
	} {
		t.Run(want, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if got, _ := recover().(string); !strings.Contains(got, want) {
					t.Errorf("panicked with %q, want %q", got, want)
				}
			}()
			bind()
		})
	}
}

// A number that doesn't fit its variable is an error, and the variable keeps the
// last one that did.
func TestBindOverflow(t *testing.T) {
	t.Parallel()

	port := uint16(80)
	n := input.NewNumber()
	row := Field("Port", n).Bind(&port)
	r := newRig(t, New(row), 40, 8)
	n.SetValue(70000)
	r.keys("ctrl+s").shows("out of range")
	if port != 80 || len(r.sent) != 0 {
		t.Errorf("port %d, sent %v", port, r.sent)
	}
	n.SetValue(443)
	r.keys("ctrl+s").hides("out of range")
	if port != 443 || len(r.sent) != 1 {
		t.Errorf("port %d, sent %v", port, r.sent)
	}
}

// account is a form with the usual kinds of fields.
type account struct {
	name, region string
	port         int
	public       bool
	domain       string
	terms        bool
}

func regions() []dropdown.Option[string] {
	return []dropdown.Option[string]{{Value: "fra", Label: "Frankfurt"}, {Value: "iad", Label: "Virginia"}}
}

func accountForm(a *account) *Form {
	return New(
		Section("Basics",
			Field("Name", input.NewText().Placeholder("my-service")).Bind(&a.name).Required().Help("Lowercase letters only."),
			Field("Region", dropdown.New(regions()...)).Bind(&a.region),
		),
		Section("Network",
			Field("Port", input.NewNumber().Min(1).Max(65535)).Bind(&a.port),
			Field("Public", control.NewSwitch("")).Bind(&a.public),
			Field("Domain", input.NewText()).Bind(&a.domain).Required().When(func() bool { return a.public }),
		),
		Section("Finish",
			Field("", control.NewCheckbox("I agree")).Bind(&a.terms).Required(),
		),
	).Title("New service").SubmitLabel("Create")
}

// Enter goes from field to field and submits from the last one. A field with an
// error keeps the focus.
func TestEnterAdvances(t *testing.T) {
	t.Parallel()

	var a account
	r := newRig(t, accountForm(&a), 60, 30)
	r.on("Name").shows("Lowercase letters only.")
	r.keys("enter").on("Name").shows("required").hides("Lowercase letters only.")
	r.keys("api", "enter").on("Region").hides("required")
	r.keys("enter", "down", "enter").on("Region") // the select takes enter to open and to pick
	if a.name != "api" || a.region != "iad" {
		t.Fatalf("name %q and region %q", a.name, a.region)
	}
	r.keys("tab").on("Port").keys("enter").on("Public").keys("enter").on("")
	r.keys("enter").shows("✗ required").on("")
	r.keys("space").hides("✗ required").keys("enter")
	if len(r.sent) != 1 || r.sent[0] != (SubmitMsg{ID: r.form.ID()}) || !a.terms {
		t.Fatalf("sent %v, terms %v", r.sent, a.terms)
	}
	if r.form.Dirty() {
		t.Error("still dirty after it was submitted")
	}
}

// Submitting shows every error, and goes to the first.
func TestSubmitInvalid(t *testing.T) {
	t.Parallel()

	a := account{public: true}
	r := newRig(t, accountForm(&a), 60, 30)
	r.keys("tab", "tab", "tab").on("Public").keys("ctrl+s").on("Name")
	if got := strings.Count(r.draw(), "required"); got != 3 || len(r.sent) != 0 {
		t.Errorf("%d errors show, want 3; sent %v\n%s", got, r.sent, r.draw())
	}
}

// An error doesn't show while a field is typed in, only once the focus leaves.
// A field that was only passed through shows none.
func TestErrorTiming(t *testing.T) {
	t.Parallel()

	var pass, again string
	r := newRig(t, New(
		Field("Password", input.NewText()).Bind(&pass).Required(),
		Field("Again", input.NewText()).Bind(&again).Validate(func() error {
			if pass != again {
				return errors.New("they differ")
			}
			return nil
		}),
		Field("Hint", input.NewText()),
	), 50, 14)
	r.keys("tab", "shift+tab").hides("required", "they differ")
	r.keys("abc", "tab", "a").hides("they differ").keys("tab").shows("they differ")
	// The error of one field goes away with an edit of another.
	r.keys("shift+tab", "shift+tab", "backspace", "backspace").hides("they differ")
}

// A field hidden by When isn't checked, and keeps its value.
func TestWhen(t *testing.T) {
	t.Parallel()

	a := account{name: "api", terms: true}
	r := newRig(t, accountForm(&a), 60, 30)
	r.hides("Domain").keys("tab", "tab", "tab").on("Public")
	r.keys("space").shows("Domain").keys("tab").on("Domain").keys("x.dev", "shift+tab", "space").hides("Domain")
	r.keys("ctrl+s")
	if a.domain != "x.dev" || a.public || len(r.sent) != 1 {
		t.Errorf("%+v, sent %v", a, r.sent)
	}

	// The focus doesn't stay on a field that's gone.
	r.keys("space", "tab").on("Domain")
	a.public = false
	r.form.Load()
	r.do(nil)
	r.on("")
}

func TestCancelAsks(t *testing.T) {
	t.Parallel()

	a := account{name: "api"}
	r := newRig(t, accountForm(&a), 70, 30)
	r.keys("esc")
	if len(r.sent) != 1 || r.sent[0] != (CancelMsg{ID: r.form.ID()}) {
		t.Fatalf("sent %v, want a CancelMsg", r.sent)
	}
	r.hides("New service ●").keys("x").shows("New service ●")
	r.keys("esc").shows("Discard the changes?", "Keep editing").hides("Create")
	r.keys("esc").on("Name").hides("Discard the changes?").shows("Create")
	r.keys("esc", "enter").on("Name").hides("Discard the changes?") // it's on the button that keeps them
	r.keys("esc", "tab", "tab").hides("Discard the changes?")       // and going on editing is an answer too
	if a.name != "apix" || len(r.sent) != 1 {
		t.Fatalf("name %q, sent %v", a.name, r.sent)
	}
	r.keys("esc", "d")
	if a.name != "api" || len(r.sent) != 2 || r.form.Dirty() {
		t.Fatalf("name %q, sent %v, dirty %v", a.name, r.sent, r.form.Dirty())
	}

	r.form.ConfirmDiscard(false)
	r.form.Focus()
	r.keys("y", "esc")
	if len(r.sent) != 3 || a.name != "api" {
		t.Errorf("name %q, sent %v", a.name, r.sent)
	}
}

func TestSubmitWith(t *testing.T) {
	t.Parallel()

	a := account{name: "api", terms: true}
	taken := errors.New("already taken")
	fail := errors.Join(At(&a.name, taken), errors.New("the server is slow"))
	r := newRig(t, accountForm(&a).SubmitWith(func() error { return fail }), 60, 30)
	r.hold = true
	r.keys("x", "ctrl+s")
	if !r.form.IsSubmitting() || len(r.held) != 1 {
		t.Fatalf("submitting %v, held %d", r.form.IsSubmitting(), len(r.held))
	}
	// While it runs, nothing changes, and it doesn't run twice.
	r.keys("z", "ctrl+s", "esc", "tab").shows("Name")
	if a.name != "apix" || len(r.held) != 1 || len(r.sent) != 0 {
		t.Fatalf("name %q, held %d, sent %v", a.name, len(r.held), r.sent)
	}
	r.hold = false
	r.do(r.held[0])
	r.on("Name").shows("already taken", "✗ the server is slow")
	if err := r.form.rows[0].Err(); !errors.Is(err, taken) || !r.form.Dirty() {
		t.Fatalf("the field's error is %v, dirty %v", err, r.form.Dirty())
	}
	// An edit drops the error of the field.
	r.keys("2").hides("already taken")
	fail = nil
	r.keys("ctrl+s").hides("the server is slow")
	if len(r.sent) != 1 || r.form.IsSubmitting() || r.form.Dirty() {
		t.Errorf("sent %v, submitting %v, dirty %v", r.sent, r.form.IsSubmitting(), r.form.Dirty())
	}
}

// A program that submits with messages of its own reports the error with SetErr,
// and the values are changes again.
func TestSetErr(t *testing.T) {
	t.Parallel()

	a := account{name: "api", terms: true}
	r := newRig(t, accountForm(&a), 60, 30)
	r.keys("x", "ctrl+s")
	if r.form.Dirty() {
		t.Fatal("dirty after it was submitted")
	}
	r.do(r.form.SetErr(At(&a.name, errors.New("already taken"))))
	r.on("Name").shows("already taken")
	if !r.form.Dirty() {
		t.Error("not dirty after what was submitted wasn't taken")
	}
	r.do(r.form.SetErr(errors.New("no connection")))
	r.shows("✗ no connection")
	r.do(r.form.SetErr(nil))
	r.hides("no connection")
	if At(&a.name, nil) != nil {
		t.Error("At of no error is an error")
	}
}

func TestValidateForm(t *testing.T) {
	t.Parallel()

	a := account{name: "api", port: 80, terms: true}
	r := newRig(t, accountForm(&a).Validate(func() error {
		if a.port < 1024 {
			return At(&a.port, errors.New("only root can use that"))
		}
		return nil
	}), 60, 30)
	r.keys("ctrl+s").on("Port").shows("only root can use that")
	r.keys("8080", "ctrl+s")
	if len(r.sent) != 1 || a.port != 8080 {
		t.Errorf("port %d, sent %v", a.port, r.sent)
	}
}

func TestWizard(t *testing.T) {
	t.Parallel()

	var a account
	r := newRig(t, accountForm(&a).Wizard(true), 70, 20)
	r.shows("◉ Basics ──── ○ Network ──── ○ Finish", "step 1 of 3", "Next").hides("Port", "Back", "Create")
	r.keys("pgdown").on("Name").shows("required", "step 1 of 3")
	r.keys("api", "enter", "pgdown").on("Port").shows("✓ Basics ━━━━ ◉ Network ──── ○ Finish", "Back")
	// Shift+tab from the first field goes back to the last one of the page before.
	r.keys("shift+tab").on("Region").shows("◉ Basics", "✓ Basics"[len("✓ "):])
	r.keys("ctrl+s").on("Port").keys("tab", "space", "pgdown").on("Domain").shows("required")
	// Going back doesn't need a valid page, whose step then shows the error.
	r.keys("pgup").on("Name").shows("◉ Basics ──── ✗ Network ──── ○ Finish")
	r.keys("pgdown").keys("tab", "tab", "x.dev", "enter").on("").shows("◉ Finish", "Create").hides("Next")
	r.keys("space", "enter")
	if len(r.sent) != 1 || r.form.Page() != 2 {
		t.Errorf("sent %v on page %d", r.sent, r.form.Page())
	}
}

// Submitting from code goes to the page with the first error, and a page that
// isn't shown is skipped.
func TestWizardPages(t *testing.T) {
	t.Parallel()

	extra := false
	var name, more string
	m := New(
		Section("One", Field("Name", input.NewText()).Bind(&name)),
		Section("Two", Field("More", input.NewText()).Bind(&more).Required()).When(func() bool { return extra }),
		Section("Three", Field("Last", input.NewText())),
		Field("After", input.NewText()),
	).Wizard(true)
	r := newRig(t, m, 60, 16)
	r.shows("◉ One ──── ○ Three").hides("Two").keys("pgdown").on("Last").shows("After")
	extra = true
	r.shows("One ━━━━ ○ Two ━━━━ ◉ Three")
	r.do(m.Submit())
	r.on("More").shows("required")
	// The page goes away while it's shown.
	extra = false
	r.do(nil)
	r.on("Name")
}

// With little room, the page scrolls to keep the field with focus in sight, with
// the section's heading.
func TestScrollsToFocus(t *testing.T) {
	t.Parallel()

	a := account{public: true}
	r := newRig(t, accountForm(&a), 60, 10)
	r.shows("Basics", "Name").hides("Port")
	r.keys("tab", "tab").on("Port").shows("Network", "Port").hides("Name")
	r.keys("tab", "tab", "tab").on("").shows("I agree").hides("Port")
	r.keys("shift+tab", "shift+tab", "shift+tab", "shift+tab", "shift+tab").on("Name").shows("Basics", "Name")
}

// Keys pressed while something outside the form has the focus aren't the form's.
func TestKeysOutside(t *testing.T) {
	t.Parallel()

	a := account{name: "api", terms: true}
	r := newRig(t, accountForm(&a), 60, 30)
	draw := func() {
		r.ui.Render(60, 30, bloom.Column(
			bloom.Fixed(1, bloom.Text("other").ID("other").Focusable()), bloom.Fill(r.form),
		))
	}
	r.focus.Set("other")
	draw()
	for _, k := range []string{"ctrl+s", "esc"} {
		if _, used := r.ui.Key(press(k)); used {
			t.Errorf("%s was used outside the form", k)
		}
	}
	r.form.Focus()
	draw()
	if _, used := r.ui.Key(press("ctrl+s")); !used {
		t.Error("ctrl+s wasn't used in the form")
	}
}

func TestRebind(t *testing.T) {
	t.Parallel()

	lk, err := key.NewMap(map[string][]string{"form.submit": {"ctrl+g"}, "select.open": {"o"}})
	if err != nil {
		t.Fatal(err)
	}
	a := account{name: "api", terms: true}
	r := newRig(t, accountForm(&a).Rebind(lk), 60, 30)
	r.shows("ctrl+g").keys("ctrl+s")
	if len(r.sent) != 0 {
		t.Fatal("ctrl+s still submits")
	}
	r.keys("ctrl+g", "tab", "o").shows("Frankfurt")
	if len(r.sent) != 1 {
		t.Errorf("sent %v", r.sent)
	}
	if cs := key.Conflicts(key.All(DefaultKeyMap())...); len(cs) != 0 {
		t.Errorf("the default keys conflict: %v", cs)
	}
}

func TestWords(t *testing.T) {
	t.Parallel()

	var a account
	r := newRig(t, accountForm(&a).Wizard(true).CancelLabel("").Words(Words{
		Next: "Weiter", Unsaved: "Verwerfen?", Progress: func(int, int) string { return "1/3" },
	}), 70, 20)
	r.shows("Weiter", "1/3").hides("Cancel", "Next").keys("x", "esc").shows("Verwerfen?", "Keep editing")
}

// The program that Run uses ends once the form is submitted or left.
func TestRunner(t *testing.T) {
	t.Parallel()

	for k, want := range map[string]bool{"ctrl+s": true, "esc": false, "ctrl+c": false} {
		ran := false
		note := func() tea.Cmd { ran = true; return nil }
		r := newRunner(New(Field("Name", input.NewText())).OnSubmit(note).OnCancel(note))
		r.Init()
		r.Update(tea.WindowSizeMsg{Width: 40, Height: 20})
		if v := r.View(); !strings.Contains(v.Content, "Name") || v.AltScreen {
			t.Errorf("it shows %q, alt screen %v", v.Content, v.AltScreen)
		}
		if _, cmd := r.Update(press(k)); cmd == nil || r.submitted != want || !r.over {
			t.Errorf("%s: submitted %v, over %v", k, r.submitted, r.over)
		}
		if ran != (k != "ctrl+c") {
			t.Errorf("%s: the program's function ran: %v", k, ran)
		}
		if v := r.View(); v.Content != "" {
			t.Errorf("%s: it left %q behind", k, v.Content)
		}
	}
}

// The fields for a time and a duration have their own messages and setters.
func TestTimeFields(t *testing.T) {
	t.Parallel()

	at, wait := datetime.NewTime(9, 30, 0), 90*time.Minute
	r := newRig(t, New(
		Field("At", datetime.NewTimeField()).Bind(&at),
		Field("For", datetime.NewDurationField()).Bind(&wait),
	), 60, 12)
	if out := r.draw(); !strings.Contains(out, "09:30") {
		t.Errorf("screen = %q, want the time that's bound", out)
	}
	r.keys("up", "enter")
	if at.Hour != 10 {
		t.Errorf("at = %v after up, want an hour later", at)
	}
	r.keys("ctrl+u", "2h", "enter")
	if wait != 2*time.Hour {
		t.Errorf("wait = %v, want 2h", wait)
	}
	if len(r.sent) != 1 {
		t.Errorf("sent %v after enter in both, want the form's SubmitMsg", r.sent)
	}
}

func TestErrFromTheStart(t *testing.T) {
	t.Parallel()

	name := ""
	row := Field("Name", input.NewText()).Bind(&name).Validate(func() error { return errors.New("no good") })
	New(row)
	if row.Err() == nil {
		t.Error("Err() = nil before the first Update, want the field's error")
	}
}

// A control's submit key goes to the next field in a form, and help says so.
func TestSubmitKeyLabel(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(Field("Name", input.NewText()), Field("Token", input.NewSecret())), 60, 12)
	for i := range 2 {
		label := ""
		for _, sc := range r.ui.Bindings() {
			for _, b := range sc.Bindings {
				if b.ID == "input.submit" {
					label = b.Label
				}
			}
		}
		if label != "next field" {
			t.Errorf("label of enter in field %d = %q, want %q", i, label, "next field")
		}
		r.keys("enter")
	}
	if len(r.sent) != 1 {
		t.Errorf("sent %v after enter in both fields, want the form's SubmitMsg", r.sent)
	}
}

// A form that's reset looks as it did at first, without the errors it showed.
func TestResetHidesErrors(t *testing.T) {
	t.Parallel()

	name, region := "", ""
	r := newRig(t, New(
		Field("Name", input.NewText()).Bind(&name).Required(),
		Field("Region", dropdown.New(regions()...)).Bind(&region).Required(),
		Field("Note", input.NewText()).Validate(func() error { return errors.New("no good") }),
	), 60, 16)
	before := r.draw()
	for range 2 {
		r.keys("ctrl+s")
		if out := r.draw(); strings.Count(out, "required") != 2 || !strings.Contains(out, "no good") {
			t.Fatalf("screen = %q, want the three errors", out)
		}
		r.form.Reset()
		if out := r.draw(); out != before {
			t.Errorf("screen after Reset:\n%s\nwant:\n%s", out, before)
		}
	}
}

// A field after a section that's hidden isn't in it, so it's still checked.
func TestFieldBesideHiddenSection(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(
		Section("More", Field("Port", input.NewNumber())).When(func() bool { return false }),
		Field("Name", input.NewText()).Required(),
	), 60, 12)
	r.keys("ctrl+s")
	if len(r.sent) != 0 || !strings.Contains(r.draw(), "required") {
		t.Errorf("sent %v from a form without its name:\n%s", r.sent, r.draw())
	}
}

// An error that Validate put at a field doesn't keep the form from being
// submitted once another field made up for it.
func TestCrossFieldError(t *testing.T) {
	t.Parallel()

	from, to := 5.0, 3.0
	r := newRig(t, New(
		Field("From", input.NewNumber()).Bind(&from),
		Field("To", input.NewNumber()).Bind(&to),
	).Validate(func() error {
		if from > to {
			return At(&to, errors.New("before the start"))
		}
		return nil
	}), 60, 12)
	r.keys("ctrl+s")
	if len(r.sent) != 0 || !strings.Contains(r.draw(), "before the start") {
		t.Fatalf("sent %v:\n%s", r.sent, r.draw())
	}
	r.keys("shift+tab", "down", "down", "ctrl+s")
	if len(r.sent) != 1 {
		t.Errorf("from %v to %v isn't submitted:\n%s", from, to, r.draw())
	}
}

// A value that the control can't take stays in the variable.
func TestBindRefused(t *testing.T) {
	t.Parallel()

	region, plan := "eu-west", "gold"
	sel, combo := dropdown.New(regions()...), dropdown.NewCombo(regions()...)
	r := newRig(t, New(Field("Region", sel).Bind(&region), Field("Plan", combo).Bind(&plan)), 60, 12)
	check := func(when string) {
		t.Helper()
		if region != "eu-west" || plan != "gold" || r.form.Dirty() {
			t.Errorf("%q and %q, dirty %v, %s", region, plan, r.form.Dirty(), when)
		}
	}
	check("at first")
	r.form.Load()
	check("after Load")
	sel.Select(0)
	r.do(nil)
	if region == "eu-west" || !r.form.Dirty() {
		t.Errorf("region = %q after another was picked", region)
	}
	r.form.Reset()
	check("after Reset")
}

// The form starts from what its controls are like once they're all set up.
func TestSetupIsNotAChange(t *testing.T) {
	t.Parallel()

	plan := ""
	choice := control.NewChoice(control.Option[string]{Value: "a"}, control.Option[string]{Value: "b"})
	r := newRig(t, New(Field("Plan", choice).Bind(&plan).Required()), 60, 12)
	if r.form.Dirty() || plan != "" {
		t.Errorf("dirty %v, plan %q, before any change", r.form.Dirty(), plan)
	}
}

// A submit that fails doesn't undo the one before, which went through.
func TestFailAfterSubmit(t *testing.T) {
	t.Parallel()

	name := "old"
	var fail error
	r := newRig(t, New(Field("Name", input.NewText()).Bind(&name)).SubmitWith(func() error { return fail }), 60, 12)
	r.keys("x", "ctrl+s")
	fail = errors.New("offline")
	r.keys("ctrl+s")
	if len(r.sent) != 1 || r.form.Dirty() {
		t.Fatalf("sent %v, dirty %v", r.sent, r.form.Dirty())
	}
	r.form.Reset()
	if name != "oldx" {
		t.Errorf("name = %q after Reset, want what was submitted", name)
	}
}

// What's typed in a combo is settled before the form uses its value.
func TestComboSettles(t *testing.T) {
	t.Parallel()

	region, tag := "", ""
	strict, free := dropdown.NewCombo(regions()...), dropdown.NewCombo(regions()...).Strict(false)
	r := newRig(t, New(
		Field("Region", strict).Bind(&region).Required(),
		Field("Tag", free).Bind(&tag),
	).SubmitWith(func() error { return nil }), 60, 16)
	r.hold = true

	r.keys("zzz", "ctrl+s")
	if len(r.held) != 0 || region != "" || !strings.Contains(r.draw(), "required") {
		t.Fatalf("%d submits with region %q:\n%s", len(r.held), region, r.draw())
	}
	strict.SetValue(regions()[0].Value)
	// Enter in a combo with nothing to pick goes on, as in the other fields.
	r.keys("enter")
	if !free.Focused() {
		t.Fatalf("enter doesn't go to the next field:\n%s", r.draw())
	}
	r.keys("mine", "enter")
	if len(r.held) != 1 || tag != "mine" || region != regions()[0].Value {
		t.Errorf("%d submits with region %q and tag %q", len(r.held), region, tag)
	}
}

// Enter makes a tag while something is typed, and goes on after that. What's typed
// becomes a tag before the form uses its value.
func TestTagsSettle(t *testing.T) {
	t.Parallel()

	var topics []string
	tags, name := dropdown.NewTags(), input.NewText()
	r := newRig(t, New(
		Field("Topics", tags).Bind(&topics).Required(),
		Field("Name", name),
	).SubmitWith(func() error { return nil }), 60, 16)
	r.hold = true

	r.keys("ctrl+s")
	if len(r.held) != 0 || !strings.Contains(r.draw(), "required") {
		t.Fatalf("%d submits without a tag:\n%s", len(r.held), r.draw())
	}
	r.keys("go", "enter")
	if !tags.Focused() || !slices.Equal(topics, []string{"go"}) {
		t.Fatalf("topics %v, focused %v", topics, tags.Focused())
	}
	r.keys("enter")
	if !name.Focused() {
		t.Fatalf("enter doesn't go to the next field:\n%s", r.draw())
	}
	r.keys("shift+tab", "tui", "ctrl+s")
	if len(r.held) != 1 || !slices.Equal(topics, []string{"go", "tui"}) {
		t.Errorf("%d submits with topics %v", len(r.held), topics)
	}
}

// Picking several options doesn't leave the field, and the form has them as they're
// picked.
func TestMultiSelect(t *testing.T) {
	t.Parallel()

	var picked []string
	multi, name := dropdown.NewMultiSelect(regions()...), input.NewText()
	r := newRig(t, New(
		Field("Regions", multi).Bind(&picked).Required(),
		Field("Name", name),
	).SubmitWith(func() error { return nil }), 60, 16)
	r.hold = true

	r.keys("ctrl+s")
	if len(r.held) != 0 || !strings.Contains(r.draw(), "required") {
		t.Fatalf("%d submits without a region:\n%s", len(r.held), r.draw())
	}
	r.keys("vir", "enter")
	if !multi.IsOpen() || !multi.Focused() || !slices.Equal(picked, []string{"iad"}) {
		t.Fatalf("picked %v, open %v, focused %v", picked, multi.IsOpen(), multi.Focused())
	}
	r.keys("fra", "enter", "tab")
	if multi.IsOpen() || !name.Focused() || !slices.Equal(picked, []string{"fra", "iad"}) {
		t.Fatalf("picked %v, open %v, name focused %v", picked, multi.IsOpen(), name.Focused())
	}
	r.keys("ctrl+s")
	if len(r.held) != 1 {
		t.Errorf("%d submits", len(r.held))
	}
}

// Text that isn't a value yet is gone too once the form is reset.
func TestResetUnparsed(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(Field("Wait", datetime.NewDurationField())), 60, 12)
	r.keys("abc")
	r.form.Reset()
	if out := r.draw(); strings.Contains(out, "abc") {
		t.Errorf("the field still has the text:\n%s", out)
	}
}

// Rows are as high as their controls are with the theme they're drawn with.
func TestMeasuresWithTheme(t *testing.T) {
	t.Parallel()

	tall := style.NewOverride(style.WithStyles(func(_ style.Scope, st *input.Styles) {
		st.Field = st.Field.Padding(1, 1)
	}))
	m := New(Field("Name", input.NewText().SetValue("hello")))
	if out := bloom.Render(60, 12, bloom.Box(lipgloss.NewStyle(), m).Override(tall)); !strings.Contains(screen(out), "hello") {
		t.Errorf("the value is cut off:\n%s", screen(out))
	}
}

// A field outside the sections is shown and checked even if the section whose page
// it's on is hidden.
func TestWizardKeepsLooseField(t *testing.T) {
	t.Parallel()

	name := input.NewText()
	r := newRig(t, New(
		Field("Name", name).Required(),
		Section("TLS", Note("About certificates"), Field("Cert", input.NewText()).Required()).
			Help("For the proxy").When(func() bool { return false }),
		Section("Done", Field("Notes", input.NewText())),
	).Wizard(true), 60, 16)
	r.shows("Name").hides("Cert", "About certificates", "For the proxy")
	r.keys("ctrl+s")
	if len(r.sent) != 0 || !name.Focused() {
		t.Fatalf("sent %v without the name:\n%s", r.sent, r.draw())
	}
	r.keys("x", "enter").shows("Notes")
}

// What's typed in a combo is settled before the next page is picked.
func TestNextPageOfCombo(t *testing.T) {
	t.Parallel()

	region := ""
	r := newRig(t, New(
		Section("Where", Field("Region", dropdown.NewCombo(regions()...)).Bind(&region)),
		Section("Zone", Field("Rack", input.NewText())).When(func() bool { return region != "" }),
		Section("Done", Field("Notes", input.NewText())),
	).Wizard(true), 60, 16)
	r.keys(regions()[0].Label, "esc")
	r.do(r.form.Next())
	r.shows("Rack")
}

// A step is counted from the page shown, even if what's typed in it hides one
// before it.
func TestStepAfterPageHides(t *testing.T) {
	t.Parallel()

	region := ""
	r := newRig(t, New(
		Section("One", Field("First", input.NewText())),
		Section("Two", Field("Second", input.NewText())).When(func() bool { return region == "" }),
		Section("Three", Field("Region", dropdown.NewCombo(regions()...)).Bind(&region)),
		Section("Four", Field("Fourth", input.NewText())),
		Section("Five", Field("Fifth", input.NewText())),
	).Wizard(true), 80, 16)
	r.do(r.form.Next())
	r.do(r.form.Next())
	r.shows("Region").keys(regions()[0].Label, "esc")
	r.do(r.form.Next())
	r.shows("Fourth")
}
