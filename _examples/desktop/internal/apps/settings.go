// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package apps

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/desktop/internal/theme"
	"bloomfx.dev/petals/collection/list"
	tea "charm.land/bubbletea/v2"
	tint "github.com/lrstanley/bubbletint/v2"
)

// SettingsPanel is the settings app. It lists the themes, and the desktop takes
// on the colors of the one under the cursor.
type SettingsPanel struct {
	list *list.Model
	want *tint.Tint // the theme that was asked for, until the desktop has it
}

// NewSettings returns the settings app, with the cursor on the theme of tint
// t. Its list has the focus of f while its window is in front.
func NewSettings(t *tint.Tint, f *bloom.Focus) *SettingsPanel {
	items := list.Items{list.Heading("Theme")}
	for _, t := range theme.Tints {
		items = append(items, list.Item{Key: t.ID, Title: t.DisplayName})
	}
	s := &SettingsPanel{}
	s.list = list.New(items).NoMatch("no such theme").FocusFrom(f).
		OnMove(func(e list.Event) tea.Cmd {
			for _, t := range theme.Tints {
				if t.ID == e.Key {
					s.want = t
					return theme.Change(t)
				}
			}
			return nil
		}).
		OnActivate(func(list.Event) tea.Cmd { return nil })
	s.list.SetCursor(t.ID)
	return s
}

// ID returns the ID of the list.
func (s *SettingsPanel) ID() bloom.ID { return s.list.ID() }

// Update passes messages on to the list. When the theme was changed somewhere
// else, the cursor goes to the new one. While it moves quickly, the desktop is a
// few themes behind, and the cursor doesn't go back to those.
func (s *SettingsPanel) Update(msg tea.Msg, f *bloom.Frame) tea.Cmd {
	if msg, ok := msg.(theme.ChangeMsg); ok {
		if t := msg.Styles.Tint; t == s.want {
			s.want = nil
		} else if s.want == nil {
			s.list.SetCursor(t.ID)
		}
	}
	cmd, _ := s.list.Update(msg, f)
	return cmd
}

func (s *SettingsPanel) Layout(ctx bloom.Context) bloom.Child { return onWindow(ctx, s.list) }
