// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command collection is a tour of the collection petal, the model behind
// every list-like petal.
//
// It shows the Go standard library's packages as a tree. Keys, clicks, the
// wheel, and the scrollbar all move the cursor. A filter matches fuzzily,
// highlights what it matched, and keeps each match's ancestors in sight. A
// selection can mark ranges.
//
// Keys: arrows (or h, j, k, l) move and expand, / filters, space marks,
// shift with a move marks a range, ctrl+a marks everything, and esc
// marks nothing. v changes the look, z the density, s the selection
// mode, g whether the cursor glides between rows, and q quits.
package main

import (
	"fmt"
	"os"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

const (
	paneList   bloom.ID = "packages"
	paneFilter bloom.ID = "filter"
)

// appKeys are the app's own bindings, which go on the outermost node.
type appKeys struct {
	Quit, Exit, Filter, Look, Density, Mode, Glide key.Binding
}

func defaultAppKeys() appKeys {
	return appKeys{
		Quit:    key.New("app.quit", "quit", "q"),
		Exit:    key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
		Filter:  key.New("app.filter", "filter", "/"),
		Look:    key.New("app.look", "look", "v"),
		Density: key.New("app.density", "density", "z"),
		Mode:    key.New("app.mode", "selection", "s"),
		Glide:   key.New("app.glide", "glide", "g"),
	}
}

// filterKeys are the bindings the app adds to the filter's own.
type filterKeys struct {
	Done key.Binding
}

func defaultFilterKeys() filterKeys {
	return filterKeys{
		Done: key.New("filter.done", "done", "esc", "enter", "down"),
	}
}

var (
	_ = key.Register(defaultAppKeys())
	_ = key.Register(defaultFilterKeys())
)

var (
	looks     = []collection.Look{collection.Bar, collection.Inverted, collection.Arrow}
	densities = []collection.Density{collection.Compact, collection.Comfortable}
	modes     = []collection.SelectionMode{collection.SelectMultiple, collection.SelectSingle, collection.SelectNone}
)

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	app   appKeys
	fk    filterKeys

	list   *collection.Model
	filter *input.Text
	bar    *help.Bar // shows the app's keys, and the filter's
	status string

	look, density, mode int
	glide               bool
}

func newModel() *model {
	m := &model{
		theme:  theme.New(tint.TintTokyoNight, colorprofile.TrueColor),
		app:    defaultAppKeys(),
		fk:     defaultFilterKeys(),
		status: "space marks",
	}
	m.ui = bloom.New(bloom.WithFocus(&m.focus), bloom.WithTheme(m.theme))
	m.list = collection.New(packages()).
		SetID(paneList).
		FocusFrom(&m.focus).
		Selection(modes[m.mode]).
		HideScrollbar(true). // on the panel's border instead
		Empty("no packages match").
		StylesFunc(m.styles).
		OnActivate(func(e collection.Event) tea.Cmd {
			m.status = "opened " + e.Key
			return nil
		}).
		OnSelect(func(msg collection.SelectMsg) tea.Cmd {
			m.status = fmt.Sprintf("%d selected", len(msg.Keys))
			return nil
		})
	m.list.SetExpanded("net", true).SetExpanded("net/http", true)
	// In the filter, enter belongs to the Done binding, which moves the
	// focus back to the list. The input's own binding for enter is
	// turned off.
	fkm := input.DefaultTextKeyMap()
	fkm.Submit = fkm.Submit.WithDisabled(true)
	m.filter = input.NewText().SetID(paneFilter).FocusFrom(&m.focus).KeyMap(fkm).
		Keys(key.Do(m.fk.Done, func() tea.Cmd { m.focus.Set(paneList); return nil })).
		Prefix("/").Placeholder("filter").
		OnChange(func(msg input.ChangeMsg) tea.Cmd {
			m.list.Filter(strings.TrimSpace(msg.Value))
			return nil
		})
	// The bar shows only the app's keys, and the filter's Done while the
	// filter is focused. Every other key, such as the list's moves or the
	// filter's editing, is made secondary, which leaves it out of the bar.
	m.bar = help.NewBar(m.ui).
		Annotate(func(h *help.Hint) {
			h.Secondary = !strings.HasPrefix(h.ID, "app.") && h.ID != m.fk.Done.ID
		})
	m.focus.Set(paneList)
	return m
}

// styles returns the list's styles in the chosen look and density, for sc,
// the scope of the layer the list is drawn on.
func (m *model) styles(sc style.Scope) collection.Styles {
	st := collection.StylesFor(sc, looks[m.look], densities[m.density])
	st.Check, st.Partial, st.Uncheck = "◆", "◈", "◇"
	if m.glide {
		st.Glide = sc.Theme().Motion(style.MotionChange)
	}
	return st
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	// Pass every message to the filter too, so that it gets pasted text
	// while it has focus.
	fcmd, _ := m.filter.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, fcmd)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "collection"
	return v
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func (m *model) handlers() []key.Handler {
	return []key.Handler{
		key.Do(m.app.Filter, func() tea.Cmd { m.focus.Set(paneFilter); return nil }),
		key.Do(m.app.Look, func() tea.Cmd { m.look = (m.look + 1) % len(looks); return nil }),
		key.Do(m.app.Density, func() tea.Cmd { m.density = (m.density + 1) % len(densities); return nil }),
		key.Do(m.app.Mode, func() tea.Cmd {
			m.mode = (m.mode + 1) % len(modes)
			m.list.Selection(modes[m.mode])
			return nil
		}),
		key.Do(m.app.Glide, func() tea.Cmd { m.glide = !m.glide; return nil }),
		key.Do(m.app.Quit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.app.Exit, func() tea.Cmd { return tea.Quit }),
	}
}

func (m *model) layout() bloom.Child {
	t := m.theme
	panel := t.On(style.Surface)

	setting := func(name, value string) bloom.Child {
		return bloom.Row(bloom.Text(name+" ").Style(t.Muted()), bloom.Text(value).Style(t.Heading()))
	}
	head := bloom.Row(
		feedback.NewBadge("collection").Tone(style.Primary).Variant(style.Solid),
		setting("look", looks[m.look].String()),
		setting("density", densities[m.density].String()),
		setting("selection", modes[m.mode].String()),
		setting("glide", map[bool]string{true: "on", false: "off"}[m.glide]),
	).Gap(3)

	// The list's scrollbar is on the panel's right border.
	list := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return bloom.Box(panel.Box(state(m.list.Focused())).Padding(0, 1), m.list).Theme(panel).
			Edge(bloom.Right, bloom.Stretch, m.list.Scrollbar(ctx))
	})
	footer := bloom.Row(bloom.Fill(bloom.Text(m.status).Style(t.Subtle()).Truncate()), m.bar)
	return bloom.Box(t.Fill().Padding(1, 2), bloom.Column(
		bloom.Fixed(1, head),
		bloom.Fixed(1, nil),
		bloom.Fixed(1, m.filter),
		bloom.Fixed(1, nil),
		bloom.Fill(list),
		bloom.Fixed(1, footer),
	)).ID("app").Keys(m.handlers()...)
}

func state(focused bool) style.State {
	if focused {
		return style.Focus
	}
	return style.Idle
}

// stdlib is some of the Go standard library's packages, by path.
var stdlib = []string{
	"archive/tar", "archive/zip", "bufio", "bytes", "cmp", "compress/bzip2",
	"compress/flate", "compress/gzip", "compress/zlib", "container/heap",
	"container/list", "container/ring", "context", "crypto/aes", "crypto/cipher",
	"crypto/ecdsa", "crypto/ed25519", "crypto/hmac", "crypto/rand", "crypto/rsa",
	"crypto/sha256", "crypto/tls", "crypto/x509", "database/sql", "embed",
	"encoding/base64", "encoding/binary", "encoding/csv", "encoding/hex",
	"encoding/json", "encoding/xml", "errors", "flag", "fmt", "go/ast",
	"go/parser", "go/token", "hash/crc32", "html/template", "image/color",
	"image/png", "io", "io/fs", "io/ioutil", "iter", "log", "log/slog", "maps", "math",
	"math/big", "math/rand", "mime/multipart", "net", "net/http",
	"net/http/cookiejar", "net/http/httptest", "net/http/httputil",
	"net/http/pprof", "net/mail", "net/netip", "net/rpc", "net/smtp", "net/url",
	"os", "os/exec", "os/signal", "path", "path/filepath", "reflect", "regexp",
	"runtime", "runtime/debug", "runtime/pprof", "slices", "sort", "strconv",
	"strings", "sync", "sync/atomic", "testing", "testing/fstest", "text/tabwriter",
	"text/template", "time", "unicode", "unicode/utf8", "unique", "unsafe",
}

// packages returns stdlib as a tree, with each package under the one its
// path is in. For example, "net/http" is under "net". io/ioutil is disabled
// and says why, and unsafe is marked as dangerous.
func packages() collection.Items {
	type node struct {
		item collection.Item
		kids []*node
	}
	root := &node{}
	byPath := map[string]*node{"": root}
	var add func(path string) *node
	add = func(path string) *node {
		if n, ok := byPath[path]; ok {
			return n
		}
		parent, name, ok := strings.CutLast(path, "/")
		if !ok {
			parent, name = "", path
		}
		p := add(parent)
		n := &node{item: collection.Item{Key: path, Text: name}}
		switch path {
		case "io/ioutil":
			n.item.Disabled, n.item.Reason = true, "deprecated: use io and os"
		case "unsafe":
			n.item.Danger = true
		}
		p.kids = append(p.kids, n)
		byPath[path] = n
		return n
	}
	for _, p := range stdlib {
		add(p)
	}
	var build func(n *node) collection.Items
	build = func(n *node) collection.Items {
		out := make(collection.Items, 0, len(n.kids))
		for _, k := range n.kids {
			it := k.item
			if len(k.kids) > 0 {
				it.Children = build(k)
			}
			out = append(out, it)
		}
		return out
	}
	return build(root)
}
