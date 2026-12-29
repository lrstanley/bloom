// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Styles is how the texts of a [Picture] look.
type Styles struct {
	// Placeholder is the box where the picture would be, when it isn't read yet,
	// or can't be shown. It's left out where there's only room for a text.
	Placeholder lipgloss.Style
	// Alt is the text in the box that says what the picture shows. Note is under
	// it, and says that it's loading, or in Error, why it doesn't show.
	Alt, Note, Error lipgloss.Style
	// Caption is the line under the picture.
	Caption lipgloss.Style
}

// DefaultStyles returns the styles of a [Picture], for drawing on sc.
func DefaultStyles(sc style.Scope) Styles {
	in := sc.Theme().On(style.Inset)
	return Styles{
		Placeholder: in.Box(style.Idle).Padding(0, 1),
		Alt:         in.Muted(),
		Note:        in.Subtle(),
		Error:       in.ToneText(style.Danger),
		Caption:     sc.Muted(),
	}
}

// ViewerStyles is how a [Viewer] looks.
type ViewerStyles struct {
	// Canvas is what's behind and around the image.
	Canvas lipgloss.Style
	// Zoom is the label in the corner. ZoomFocused is the label while the viewer
	// has focus.
	Zoom, ZoomFocused lipgloss.Style
	// Picture is for what shows in place of the image.
	Picture Styles
}

// DefaultViewerStyles returns the styles of a [Viewer], for drawing on sc.
func DefaultViewerStyles(sc style.Scope) ViewerStyles {
	label := sc.Theme().On(style.Overlay)
	return ViewerStyles{
		Canvas:      sc.Fill(),
		Zoom:        label.Filled(label.Muted()).Padding(0, 1),
		ZoomFocused: sc.Tone(style.Primary, style.Solid, style.Idle).Padding(0, 1),
		Picture:     DefaultStyles(sc),
	}
}

// ThumbnailsStyles is how [Thumbnails] look.
type ThumbnailsStyles struct {
	// Tile is the box around a thumbnail, TileHover is the one under the pointer,
	// and Selected the selected one, which is SelectedFocused while the thumbnails
	// have focus. They take the same room.
	Tile, TileHover, Selected, SelectedFocused lipgloss.Style
	// Caption is the line under a thumbnail, and CaptionSelected the line under the
	// selected one.
	Caption, CaptionSelected lipgloss.Style
	// Empty is the text that shows when there are no thumbnails.
	Empty lipgloss.Style
	// Scrollbar is how the scrollbar looks, and ScrollbarHover how it looks under
	// the pointer.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle
	// Picture is for what shows in place of a thumbnail.
	Picture Styles
}

// DefaultThumbnailsStyles returns the styles of [Thumbnails], for drawing on sc.
func DefaultThumbnailsStyles(sc style.Scope) ThumbnailsStyles {
	line := sc.Frame(style.Neutral, style.Idle)
	return ThumbnailsStyles{
		Tile:            line.Border(lipgloss.HiddenBorder()),
		TileHover:       line,
		Selected:        line.BorderForeground(sc.LineStrong().GetForeground()),
		SelectedFocused: sc.Frame(style.Neutral, style.Focus),
		Caption:         sc.Muted(),
		CaptionSelected: sc.Heading(),
		Empty:           sc.Muted(),
		Scrollbar:       bloom.ScrollbarStyle{ThumbStyle: sc.Line()},
		ScrollbarHover:  bloom.ScrollbarStyle{ThumbStyle: sc.LineStrong()},
		Picture:         DefaultStyles(sc),
	}
}
