// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package menubox places the scrollbar of a menu: on the right border of its box, or
// in a column beside its rows if the box has none.
package menubox

import (
	"bloomfx.dev/bloom"
	"charm.land/lipgloss/v2"
)

// RowsTall returns how tall n rows are, with gap lines between them.
func RowsTall(n, gap int) int {
	if n <= 0 {
		return 0
	}
	return n + (n-1)*gap
}

// BarBeside reports whether the scrollbar goes in a column beside the rows, in a menu
// in box. The rows are tall lines, the menu is h, and foot lines go under the rows. It
// does if the box has no right border and the rows don't all fit.
func BarBeside(box *lipgloss.Style, tall, h, foot int) bool {
	return box.GetBorderRightSize() == 0 && tall > h-box.GetVerticalFrameSize()-foot
}

// BarOnBorder puts bar, drawn in bars, on the right border of node, which has the frame
// box. A thumb with no color of its own takes the border's color.
func BarOnBorder(node bloom.BoxNode, box *lipgloss.Style, bar bloom.ScrollbarNode, bars bloom.ScrollbarStyle) bloom.BoxNode {
	if _, unset := bars.ThumbStyle.GetForeground().(lipgloss.NoColor); unset {
		bars.ThumbStyle = bars.ThumbStyle.Foreground(box.GetBorderRightForeground())
	}
	return node.Edge(bloom.Right, bloom.Stretch, bar.Style(bars))
}
