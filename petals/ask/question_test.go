// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
)

var errShort = errors.New("too short")

func long(s string) error {
	if len(s) < 3 {
		return errShort
	}
	return nil
}

func TestText(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		q    func(s *Session) *Question[string]
		keys []string
		want string
		left string // what stays on the screen, or "" if the question isn't answered
		note string
	}{
		"typed":    {func(s *Session) *Question[string] { return s.Text("Name") }, []string{"a", "p", "i", "enter"}, "api", "  Name            api", ""},
		"empty":    {func(s *Session) *Question[string] { return s.Text("Name") }, []string{"enter"}, "", "  Name", ""},
		"default":  {func(s *Session) *Question[string] { return s.Text("Name").Default("web") }, []string{"enter"}, "web", "  Name            web", ""},
		"replaces": {func(s *Session) *Question[string] { return s.Text("Name").Default("web") }, []string{"x", "enter"}, "x", "  Name            x", ""},
		"required": {func(s *Session) *Question[string] { return s.Text("Name").Required() }, []string{"enter"}, "", "", "✗ required"},
		"invalid":  {func(s *Session) *Question[string] { return s.Text("Name").Validate(long) }, []string{"a", "enter"}, "", "", "✗ too short"},
		"fixed":    {func(s *Session) *Question[string] { return s.Text("Name").Validate(long) }, []string{"a", "enter", "b", "c", "enter"}, "abc", "  Name            abc", ""},
		"described": {func(s *Session) *Question[string] {
			return s.Text("Name").Describe(strings.ToUpper)
		}, []string{"a", "enter"}, "a", "  Name            A", ""},
		"password":    {func(s *Session) *Question[string] { return s.Password("Token") }, []string{"a", "b", "enter"}, "ab", "  Token           ●●●●●●●●", ""},
		"no password": {func(s *Session) *Question[string] { return s.Password("Token").Required() }, []string{"enter"}, "", "", "✗ required"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, a := asks(t, tt.q(drawn()))
			r.keys(tt.keys...)
			if got := plain(r.p.left); got != tt.left || a.answer != tt.want {
				t.Errorf("answered %q and left %q, want %q and %q", a.answer, got, tt.want, tt.left)
			}
			if r.p.over != (tt.left != "") {
				t.Errorf("over is %v", r.p.over)
			}
			if tt.note != "" {
				r.shows(tt.note)
			}
		})
	}
}

// An error stays until the answer changes, and what was typed stays with it.
func TestErrorClears(t *testing.T) {
	t.Parallel()

	r, _ := asks(t, drawn().Text("Name").Help("At least 3 letters.").Validate(long))
	r.shows("At least 3 letters.")
	r.keys("a", "enter").shows("✗ too short").shows("Name            a")
	r.keys("left").shows("✗ too short")
	r.keys("b").shows("At least 3 letters.").shows("ba")
}

func TestConfirm(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		def  bool
		msgs []tea.Msg
		want bool
		over bool
	}{
		"enter":   {false, []tea.Msg{press("enter")}, false, true},
		"default": {true, []tea.Msg{press("enter")}, true, true},
		"y":       {false, []tea.Msg{press("y")}, true, true},
		"n":       {true, []tea.Msg{press("n")}, false, true},
		"moves":   {false, []tea.Msg{press("left"), press("enter")}, true, true},
		"pasted":  {false, []tea.Msg{tea.PasteStartMsg{}, tea.PasteMsg{Content: "y\n"}, tea.PasteEndMsg{}}, false, false},
		"other":   {false, []tea.Msg{press("x")}, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, a := asks(t, drawn().Confirm("Sure?").Default(tt.def))
			r.send(tt.msgs...)
			if a.answer != tt.want || r.p.over != tt.over {
				t.Errorf("answered %v (over: %v), want %v (over: %v)", a.answer, r.p.over, tt.want, tt.over)
			}
		})
	}
}

func cities() []Option[string] {
	return []Option[string]{
		{Value: "fra", Label: "Frankfurt", Detail: "Germany"},
		{Value: "iad", Label: "Virginia", Disabled: true, Why: "it's full"},
		{Value: "sin", Label: "Singapore"},
	}
}

func TestSelect(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		def  string
		keys []string
		want string
		over bool
	}{
		"first":    {"", []string{"enter"}, "fra", true},
		"default":  {"sin", []string{"enter"}, "sin", true},
		"moves":    {"", []string{"down", "down", "enter"}, "sin", true},
		"disabled": {"", []string{"down", "enter"}, "", false},
		"unknown":  {"mars", []string{"enter"}, "fra", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			q := drawn().Select("City", cities()...)
			if tt.def != "" {
				q.Default(tt.def)
			}
			r, a := asks(t, q)
			r.keys(tt.keys...)
			if a.answer != tt.want || r.p.over != tt.over {
				t.Errorf("answered %q (over: %v), want %q (over: %v)", a.answer, r.p.over, tt.want, tt.over)
			}
			if !tt.over {
				r.shows("✗ Virginia isn't available: it's full")
			}
		})
	}
}

// In a list with a filter, enter picks from what it leaves, and esc closes it before it
// cancels.
func TestSelectFilter(t *testing.T) {
	t.Parallel()

	n := make([]int, 30)
	for i := range n {
		n[i] = i + 1
	}
	r, a := asks(t, drawn().Select("Size", Options(n...)...).Rows(5))
	r.keys("/", "2", "7").shows("27").keys("enter")
	if a.answer != 27 || plain(r.p.left) != "  Size            27" {
		t.Errorf("answered %d and left %q", a.answer, r.p.left)
	}

	r, a = asks(t, drawn().Select("Size", Options(n...)...).Rows(5))
	r.keys("/", "x", "enter").shows("✗ nothing is selected")
	r.keys("esc")
	if r.p.over {
		t.Fatal("esc canceled instead of closing the filter")
	}
	r.keys("esc")
	if !r.p.over || !errors.Is(r.p.err, ErrCanceled) || a.answer != 0 {
		t.Errorf("over: %v, err: %v", r.p.over, r.p.err)
	}
}

func TestMultiSelect(t *testing.T) {
	t.Parallel()

	r, a := asks(t, drawn().MultiSelect("Cities", cities()...).Default([]string{"sin"}).Required())
	r.keys("space", "enter")
	if !slices.Equal(a.answer, []string{"fra", "sin"}) || plain(r.p.left) != "  Cities          Frankfurt, Singapore" {
		t.Errorf("answered %q and left %q", a.answer, r.p.left)
	}

	r, _ = asks(t, drawn().MultiSelect("Cities", cities()...).Required())
	r.keys("enter").shows("✗ required").keys("space")
	if strings.Contains(plain(r.view()), "required") {
		t.Errorf("the error stayed:\n%s", plain(r.view()))
	}

	r, a = asks(t, drawn().MultiSelect("Cities", cities()...))
	r.keys("enter")
	if len(a.answer) != 0 || plain(r.p.left) != "  Cities          none" {
		t.Errorf("answered %q and left %q", a.answer, r.p.left)
	}
}

func TestCancelQuestion(t *testing.T) {
	t.Parallel()

	why := errors.New("out of time")
	for name, tt := range map[string]struct {
		msg  tea.Msg
		want error
	}{
		"esc":       {press("esc"), ErrCanceled},
		"ctrl+c":    {press("ctrl+c"), ErrCanceled},
		"interrupt": {tea.InterruptMsg{}, ErrCanceled},
		"quit":      {tea.QuitMsg{}, ErrCanceled},
		"context":   {canceledMsg{why}, why},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, _ := asks(t, drawn().Text("Name"))
			r.keys("a").send(r.p.filter(r.p, tt.msg))
			if !errors.Is(r.p.err, tt.want) || plain(r.p.left) != "  Name            canceled" {
				t.Errorf("ended with %v and left %q", r.p.err, r.p.left)
			}
			if _, ok := r.p.filter(r.p, tea.QuitMsg{}).(tea.QuitMsg); !ok {
				t.Error("its own quit doesn't end it")
			}
		})
	}
}

func TestRebind(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{"ask.submit": {"ctrl+s"}, "ask.yes": {"j"}})
	if err != nil {
		t.Fatal(err)
	}
	r, a := asks(t, drawn().Rebind(km).Confirm("Sure?"))
	r.keys("enter", "y")
	if r.p.over {
		t.Fatal("the default keys still answer")
	}
	r.keys("j")
	if !r.p.over || !a.answer {
		t.Errorf("over: %v, answer: %v", r.p.over, a.answer)
	}
	r, _ = asks(t, drawn().Rebind(km).Text("Name"))
	r.keys("a", "ctrl+s")
	if !r.p.over {
		t.Error("ctrl+s doesn't submit")
	}
}

// Without anyone to ask, a question is answered with its default.
func TestUnattended(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	var b strings.Builder
	s := New().Output(&b).Unattended(true)
	if v, err := s.Text("Name").Default("api").Ask(ctx); v != "api" || err != nil {
		t.Errorf("got %q, %v", v, err)
	}
	if v, err := s.MultiSelect("Cities", cities()...).Default(nil).Ask(ctx); len(v) != 0 || err != nil {
		t.Errorf("got %q, %v", v, err)
	}
	if v, err := s.Confirm("Is this the one that you want?").Default(true).Ask(ctx); !v || err != nil {
		t.Errorf("got %v, %v", v, err)
	}
	want := "  Name            api\n  Cities          none\n  Is this the one that you want?  Yes\n"
	if b.String() != want {
		t.Errorf("wrote %q, want %q", b.String(), want)
	}

	for name, tt := range map[string]struct {
		ask  func() error
		want error
		says string
	}{
		"no default": {func() error { _, err := s.Text("Region").Ask(ctx); return err }, ErrNoAnswer, `ask "Region": `},
		"invalid":    {func() error { _, err := s.Text("Name").Default("a").Validate(long).Ask(ctx); return err }, errShort, `ask "Name": the default isn't valid: too short`},
		"empty":      {func() error { _, err := s.Text("Name").Default("").Required().Ask(ctx); return err }, input.ErrRequired, "required"},
		"unknown":    {func() error { _, err := s.Select("City", cities()...).Default("mars").Ask(ctx); return err }, nil, "mars isn't one of the options"},
		"disabled":   {func() error { _, err := s.Select("City", cities()...).Default("iad").Ask(ctx); return err }, nil, "Virginia isn't available: it's full"},
	} {
		err := tt.ask()
		if err == nil || !strings.Contains(err.Error(), tt.says) || tt.want != nil && !errors.Is(err, tt.want) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if b.String() != want {
		t.Errorf("a question without an answer wrote %q", strings.TrimPrefix(b.String(), want))
	}
}

func TestContextDone(t *testing.T) {
	t.Parallel()

	why := errors.New("out of time")
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(why)
	s := New().Output(&strings.Builder{})
	if _, err := s.Text("Name").Default("api").Ask(ctx); !errors.Is(err, why) {
		t.Errorf("Ask returned %v", err)
	}
	if err := s.Spin(ctx, "Build", nil); !errors.Is(err, why) {
		t.Errorf("Spin returned %v", err)
	}
}

// What's left of a question keeps the answer where there's little room, and cuts the label.
func TestAnswerFits(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		label, answer string
		look          Look
		want          string
	}{
		"fits":         {"Name", "api", Columns, "  Name            api"},
		"column":       {"Cities", "Frankfurt, Singapore", Columns, "  Cities  Frankfurt, Singapore"},
		"long label":   {"Replace tui-web in production?", "Yes", Columns, "  Replace tui-web in produ…  Yes"},
		"marks":        {"Replace tui-web in production?", "Yes", Marks, "✓ Replace tui-web in produ…  Yes"},
		"guide":        {"Replace tui-web in production?", "Yes", Guide, "◇ Replace tui-web in produ…  Yes"},
		"both long":    {"Replace tui-web in production?", "No, because it's Friday", Columns, "  Replace tui-…  No, because it…"},
		"short answer": {"Name", "a name that is far too long for it", Columns, "  Name  a name that is far too …"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := drawn().Look(tt.look)
			if got := plain(s.render(32, s.st().answered(tt.label, tt.answer, false, 32))); got != tt.want {
				t.Errorf("drew %q, want %q", got, tt.want)
			}
		})
	}
}
