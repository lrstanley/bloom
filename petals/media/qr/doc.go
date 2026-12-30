// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package qr shows text as a QR code, such as a link to open on a phone, or the
// secret to set up an authenticator with. It encodes the text itself.
//
//	m.link = qr.New("https://bloomfx.dev")
//
// Place a [Code] in a layout like any other child. It's in the middle of its room,
// with the light quiet zone around it that a scanner needs. It takes no keys or
// focus. [Code.SetText] and [Code.Level] change it at any time.
//
// # Size
//
// A code can't shrink or be cut and still scan, so its text decides its size.
// [Code.Measure] returns it. The code for a short link takes 33×17 cells, and a
// longer text takes more.
//
// The quiet zone is 4 modules wide, as the standard asks. In less room, it narrows
// to 2, which phones still scan. If the code doesn't fit even then, a message says
// that there's too little room, and how much it needs.
//
// The [Level] is how much of the code can be unreadable. The default, [L], gives the
// smallest code. A higher one is for a code that will be covered in part, or printed.
//
// # Colors
//
// A code is black on white in every theme, because that's what every scanner reads.
// These are the only colors of a petal that don't come from the theme.
// [style.WithStyles] and [Code.StylesFunc] can change them. Keep the dark modules
// much darker than the light ones.
//
// With only a foreground, the page shows through in place of the other color:
//
//	m.link.StylesFunc(func(sc style.Scope) qr.Styles {
//		st := qr.DefaultStyles(sc)
//		st.Code = sc.Text()
//		return st
//	})
//
// The modules that have to look light are then drawn if the theme is dark, along with
// the quiet zone, and those that have to look dark if it's light. The same goes for a
// terminal without colors.
// A theme that doesn't know the terminal's background is dark, so on a light page, it
// draws the code light on dark.
//
// [Code.Inverted] swaps dark and light. On a light page, where a white quiet zone
// can't be told from the page, the code then stands out. Most phones scan it, but
// some scanners don't. In a code without a background, it also corrects a theme that
// is wrong about the page.
//
// # Without a layout
//
// [Encode] returns only the modules, as a [Matrix], for example to draw a code as an
// image.
package qr
