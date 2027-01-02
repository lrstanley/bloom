// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package key

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
)

// registry holds the bindings given to [Register], by ID. scopes holds the
// IDs of each keymap given to it, because each keymap is one scope.
var registry struct {
	mu     sync.RWMutex
	byID   map[string]Binding
	scopes [][]string
}

// Register records the bindings of km by ID, with their keys as the
// defaults, and returns km. A [Map] then knows the IDs, and help and docs
// can list the bindings with [Registered].
//
// km is a keymap in any form that [All] accepts, for example the result of a
// widget's DefaultKeyMap(). Widgets register their keymaps when their
// package is initialized. An app registers its own:
//
//	var _ = key.Register(DefaultKeyMap())
//
// The bindings of one keymap form one scope, because they belong to one
// widget. A [Map] that binds a key twice within a scope reports it (see
// [Map.Conflicts]). Register the keymap of each scope on its own.
//
// Bindings that share an ID mean the same thing, and the first one
// registered is kept. Register panics on a binding without an ID, and on a
// key that isn't [Valid]. Those are mistakes in the program rather than in
// the user's config.
func Register[K any](km K) K {
	bs := All(km)
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if registry.byID == nil {
		registry.byID = map[string]Binding{}
	}
	var scope []string
	for _, b := range bs {
		if b.ID == "" {
			panic(fmt.Sprintf("key: registering a binding with no ID (label %q)", b.Label))
		}
		for _, k := range b.Keys {
			if err := Valid(k); err != nil {
				panic(fmt.Sprintf("key: registering %s: %v", b.ID, err))
			}
		}
		if _, ok := registry.byID[b.ID]; !ok {
			registry.byID[b.ID] = b
		}
		if !slices.Contains(scope, b.ID) {
			scope = append(scope, b.ID)
		}
	}
	if len(scope) > 0 {
		registry.scopes = append(registry.scopes, scope)
	}
	return km
}

// Registered returns every binding given to [Register], sorted by ID and
// with its default keys. Use it, for example, for docs or a settings screen.
func Registered() []Binding {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	ids := slices.Sorted(maps.Keys(registry.byID))
	out := make([]Binding, len(ids))
	for i, id := range ids {
		out[i] = registry.byID[id]
	}
	return out
}

// Scopes returns the bindings of each keymap given to [Register], in the order
// they were given and with their default keys. Resolve them with a [Map] to
// find what its conflicts leave out, such as a key that a sequence starts with:
//
//	for _, scope := range key.Scopes() {
//		for i, b := range scope {
//			scope[i] = km.Resolve(b)
//		}
//		conflicts = append(conflicts, key.Conflicts(scope...)...)
//	}
//
// That also lists the bindings that take turns, which share a key by default. An
// ID that more than one keymap has is in the scope of each.
func Scopes() [][]Binding {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	out := make([][]Binding, len(registry.scopes))
	for i, ids := range registry.scopes {
		out[i] = make([]Binding, len(ids))
		for j, id := range ids {
			out[i][j] = registry.byID[id]
		}
	}
	return out
}

// Default returns the binding registered with id, with its default keys. It
// returns false if there is none.
func Default(id string) (Binding, bool) {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	b, ok := registry.byID[id]
	return b, ok
}

// Lookup resolves bindings by ID to the ones an app uses, for example with
// the user's keys. A [Map] is a Lookup. Give one to bloom's Root to resolve
// every binding it routes. A widget that uses [Keys] can follow one too, so
// that a rebinding also reaches widgets that were built before it.
type Lookup interface {
	// Resolve returns b as the app uses it.
	Resolve(b Binding) Binding
	// Version changes whenever the results of Resolve might. A widget
	// resolves its bindings again only then, rather than on each key press.
	Version() uint64
}

// Map holds the user's keys by binding ID, in place of the default keys. It
// is a [Lookup]. Give it to bloom's Root with WithKeymap. Every binding
// whose ID is in the Map is then rebound, wherever the binding is used.
//
// Make one with [NewMap]. The zero value has no overrides and is ready to
// use. A Map must not be changed from several goroutines at once.
type Map struct {
	overrides map[string][]string
	version   uint64
}

// NewMap returns a keymap that overrides the keys of registered bindings
// (see [Register]). overrides holds the new keys by binding ID, for example
// from a config file:
//
//	km, err := key.NewMap(map[string][]string{
//		"listbox.down": {"down", "ctrl+n"},
//		"app.quit":     {"ctrl+q"},
//	})
//
// An empty list of keys turns a binding off.
//
// NewMap always returns a usable Map, along with an error that describes
// every problem in overrides:
//
//   - An unknown ID or a key that isn't [Valid] is an error, so that typos
//     are caught. That override is skipped, and the others still apply.
//   - A key that another binding of the same scope already has is an error
//     too (see [Map.Conflicts]). That override still applies, because the
//     user must choose which of the two bindings to change.
func NewMap(overrides map[string][]string) (*Map, error) {
	m := &Map{}
	err := m.Set(overrides)
	return m, err
}

// Set replaces every override, and reports errors as [NewMap] does.
// Everything that holds m sees the change, so settings can change while the
// app runs.
func (m *Map) Set(overrides map[string][]string) error {
	next := make(map[string][]string, len(overrides))
	var errs []error
	for _, id := range slices.Sorted(maps.Keys(overrides)) {
		keys := overrides[id]
		if err := check(id, keys); err != nil {
			errs = append(errs, err)
			continue
		}
		next[id] = slices.Clone(keys)
	}
	m.overrides = next
	m.version++
	errs = append(errs, conflictErr(m.conflicts(func(id string) bool { _, ok := next[id]; return ok })))
	return errors.Join(errs...)
}

// Bind sets the keys of the binding with id, for example from a rebinding
// screen. Giving no keys turns the binding off. A key that another binding
// of the same scope has is still set, and is reported as an error. An
// unknown ID or an invalid key is an error too, and changes nothing.
func (m *Map) Bind(id string, keys ...string) error {
	if err := check(id, keys); err != nil {
		return err
	}
	if m.overrides == nil {
		m.overrides = map[string][]string{}
	}
	m.overrides[id] = slices.Clone(keys)
	m.version++
	return conflictErr(m.conflicts(func(other string) bool { return other == id }))
}

// Conflicts returns the keys that more than one binding of a scope has,
// after the overrides in m. A scope is the bindings of one keymap given to
// [Register]. Use it to warn about conflicts in a rebinding screen.
//
// A sequence and a binding on the start of it, such as "g g" and "g", both
// work, so they aren't listed. The [Conflicts] function does list them, for
// each of the [Scopes].
//
// Two bindings that share a key by default aren't listed either, whatever keys
// they have now. They take turns, such as enter to open a row and enter to keep
// what's typed in it (see [Handler.When]).
func (m *Map) Conflicts() []Conflict { return m.conflicts(nil) }

// conflicts returns the conflicts of m. If of isn't nil, only conflicts with
// a binding whose ID it reports true for are returned.
func (m *Map) conflicts(of func(id string) bool) []Conflict {
	scopes := Scopes()
	var out []Conflict
	seen := map[string]bool{}
	for _, bs := range scopes {
		for i := range bs {
			bs[i] = m.Resolve(bs[i])
		}
		for _, c := range Conflicts(bs...) {
			if c.Prefix {
				continue
			}
			c.Bindings = clashing(c.Bindings)
			if len(c.Bindings) == 0 || (of != nil && !slices.ContainsFunc(c.Bindings, func(b Binding) bool { return of(b.ID) })) {
				continue
			}
			k := c.Key + "\x00" + strings.Join(conflictIDs(c), " ")
			if !seen[k] {
				seen[k] = true
				out = append(out, c)
			}
		}
	}
	return out
}

// clashing returns those of bs that can't share a key with each of the others. bs
// have one in common now, and two of them can share it if they share one by default.
func clashing(bs []Binding) []Binding {
	var out []Binding
	for _, b := range bs {
		if slices.ContainsFunc(bs, func(o Binding) bool {
			return o.ID != b.ID && !shareKey(b.ID, o.ID)
		}) {
			out = append(out, b)
		}
	}
	return out
}

// shareKey reports whether the bindings with these IDs have a key in common by
// default.
func shareKey(id, other string) bool {
	a, _ := Default(id)
	b, _ := Default(other)
	return slices.ContainsFunc(a.Keys, func(k string) bool {
		return slices.ContainsFunc(b.Keys, func(o string) bool {
			return slices.Equal(strings.Fields(k), strings.Fields(o))
		})
	})
}

// conflictErr returns an error that lists cs, or nil if cs is empty.
func conflictErr(cs []Conflict) error {
	errs := make([]error, 0, len(cs))
	for _, c := range cs {
		errs = append(errs, fmt.Errorf("key: %q is bound to more than one of a scope: %s", c.Key, strings.Join(conflictIDs(c), ", ")))
	}
	return errors.Join(errs...)
}

// conflictIDs returns the IDs of the bindings in c.
func conflictIDs(c Conflict) []string {
	ids := make([]string, len(c.Bindings))
	for i, b := range c.Bindings {
		ids[i] = b.ID
	}
	return ids
}

// Reset removes the override of the binding with id, which gives the binding
// its default keys again.
func (m *Map) Reset(id string) {
	if _, ok := m.overrides[id]; ok {
		delete(m.overrides, id)
		m.version++
	}
}

// Overrides returns the overrides, keyed by binding ID. Use it, for example,
// to save them to a config file.
func (m *Map) Overrides() map[string][]string {
	out := make(map[string][]string, len(m.overrides))
	for id, keys := range m.overrides {
		out[id] = slices.Clone(keys)
	}
	return out
}

// Resolve returns b with the user's keys, if the user rebound it. Its
// [Binding.Help] is then cleared, because it was written for the default
// keys, so help shows the first of the new keys. A disabled binding
// stays disabled.
func (m *Map) Resolve(b Binding) Binding {
	if m != nil {
		if k, ok := m.overrides[b.ID]; ok {
			b.Keys, b.Help = k, ""
		}
	}
	return b
}

// Version changes with each change to m.
func (m *Map) Version() uint64 {
	if m == nil {
		return 0
	}
	return m.version
}

// check returns an error unless id is registered and all of keys are valid.
func check(id string, keys []string) error {
	if _, ok := Default(id); !ok {
		return fmt.Errorf("key: unknown binding %q", id)
	}
	var errs []error
	for _, k := range keys {
		if err := Valid(k); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

// Keys holds a widget's keymap K with an app's [Lookup] applied to it. Use
// it in a widget that matches keys in its Update rather than with [Handler]s
// on its nodes. K is a struct of bindings, which may contain more
// such structs.
//
// A widget's binding is settled in these steps, each able to change the
// result of the one before:
//
//  1. The widget sets the defaults.
//  2. The code that builds the widget makes its changes, such as other keys
//     or Disabled.
//  3. The app's Lookup replaces the keys by ID, so the user's keys win over
//     those of step 2.
//  4. The widget makes its own changes as it runs.
//
// Disabled holds through every step. If the code that builds the widget
// disables a binding, rebinding that binding doesn't enable it.
type Keys[K any] struct {
	own, cur K
	lk       Lookup
	ver      uint64
}

// NewKeys returns a Keys for the keymap own, without a lookup.
func NewKeys[K any](own K) Keys[K] { return Keys[K]{own: own, cur: own} }

// Set sets the widget's own keymap, which is its defaults with the changes
// of the code that builds the widget.
func (k *Keys[K]) Set(own K) {
	k.own = own
	k.resolve()
}

// Use makes k follow lk. If lk is nil, k uses only its own keymap.
func (k *Keys[K]) Use(lk Lookup) {
	k.lk = lk
	k.resolve()
}

// Sync resolves k's bindings again if the lookup has changed since the last
// time, and reports whether it did. Use it in a widget that passes parts of
// its keymap on, for example to a list inside it.
func (k *Keys[K]) Sync() bool {
	if k.lk == nil || k.lk.Version() == k.ver {
		return false
	}
	k.resolve()
	return true
}

// Get returns the keymap in effect, after calling [Keys.Sync].
func (k *Keys[K]) Get() *K {
	k.Sync()
	return &k.cur
}

func (k *Keys[K]) resolve() {
	k.cur = k.own
	if k.lk != nil {
		k.ver = k.lk.Version()
		each(reflect.ValueOf(&k.cur).Elem(), true, func(b *Binding) { *b = k.lk.Resolve(*b) })
	}
}

// All returns the bindings of the keymap km, in field order. km is a
// [Binding], a slice or array of bindings or structs, or a struct whose
// fields are any of these. It can also be a pointer to one of them.
// Unexported fields are skipped. All panics if km isn't a keymap.
func All(km any) []Binding {
	v := reflect.ValueOf(km)
	for v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if !isKeymap(v.Type()) {
		panic(fmt.Sprintf("key: %T is not a keymap", km))
	}
	c := reflect.New(v.Type()).Elem()
	c.Set(v)
	var out []Binding
	each(c, false, func(b *Binding) { out = append(out, *b) })
	return out
}

// Each calls fn with a pointer to each binding of a keymap, so that fn can
// change the binding in place. km is a pointer to the keymap, and its
// bindings are visited as by [All]. For example, this hides every binding of
// a widget's keymap from help:
//
//	key.Each(&km.Edit, func(b *key.Binding) { *b = b.WithHidden() })
//
// Slices of bindings are copied first. If the keymap was copied from
// another, the other one keeps its bindings.
func Each(km any, fn func(*Binding)) {
	v := reflect.ValueOf(km)
	if v.Kind() != reflect.Pointer || v.IsNil() || !isKeymap(v.Elem().Type()) {
		panic(fmt.Sprintf("key: %T is not a pointer to a keymap", km))
	}
	each(v.Elem(), true, fn)
}

var bindingType = reflect.TypeFor[Binding]()

// isKeymap reports whether t is a type that [All] can find bindings in.
func isKeymap(t reflect.Type) bool {
	switch t.Kind() { //nolint:exhaustive // nothing else holds bindings.
	case reflect.Struct:
		return true
	case reflect.Slice, reflect.Array:
		return t.Elem() == bindingType || t.Elem().Kind() == reflect.Struct
	}
	return false
}

// each calls fn with each binding in v, an addressable keymap. If own is
// set, it copies each slice before fn can change it, so that a keymap that v
// was copied from keeps its bindings.
func each(v reflect.Value, own bool, fn func(*Binding)) {
	switch v.Kind() { //nolint:exhaustive // nothing else holds bindings.
	case reflect.Struct:
		if v.Type() == bindingType {
			fn(v.Addr().Interface().(*Binding)) //nolint:errcheck // v is a Binding
			return
		}
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				each(v.Field(i), own, fn)
			}
		}
	case reflect.Slice:
		if own && !v.IsNil() {
			c := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
			reflect.Copy(c, v)
			v.Set(c)
		}
		fallthrough
	case reflect.Array:
		for i := range v.Len() {
			each(v.Index(i), own, fn)
		}
	}
}
