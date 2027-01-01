// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package markdown shows Markdown: headings, lists, quotes, tables, code with its
// colors and a button to copy it, and links to follow. The text wraps to the width there
// is. It can be searched and selected, and its headings are a table of contents that goes
// beside the text or anywhere else in a program.
//
//	m.doc = markdown.New(readme).Title("README.md").Boxed(true).Sidebar(markdown.Left).
//		FocusFrom(&m.focus)
//
// Only what's in sight is laid out, so a book costs what a page does once it's opened. For
// another width, all of it is measured again.
//
// The package is a module of its own, since it needs a parser:
//
//	go get bloomfx.dev/petals/content/markdown
//
// # What it reads
//
// It reads GitHub's Markdown: CommonMark, with tables, task lists, struck text and bare
// links, notes such as "> [!TIP]", and footnotes. Of HTML, it draws the text, and knows
// the tags for parts of it, such as <b>, <kbd>, <a>, <img>, <br> and <h2>. Data at the start
// between lines of "---" isn't shown.
//
// The document can come from anyone. Nothing in it reaches the terminal as an escape code,
// so it can't set the clipboard or the colors, for example. A control character, also one
// written as an entity, shows as its symbol, such as "␛", and one that hides or reorders text
// as its code, such as "<U+202E>". They're the same in what's copied, and in what the
// program gets, such as a [Heading], a [Block] or a [LinkMsg]. Only links to the web and to
// mail are links in the terminal.
//
// # The contents
//
// [View.Contents] returns the document's headings as [Contents], which is a widget of its
// own. It marks the section that's being read, and moving in it scrolls the text. There are
// three ways to place it.
//
// In the view, with [View.Sidebar]. It then leaves when there's no room beside the text,
// and the t key opens it over the text.
//
// Somewhere else in the program, by drawing it there. The two stay in step wherever they
// are, and there's nothing to pass between them:
//
//	bloom.Row(
//		bloom.Fixed(24, bloom.Column(bloom.Auto(m.pages), bloom.Fill(m.doc.Contents()))),
//		bloom.Fill(m.doc),
//	)
//
// In a popover or a dialog, that [View.OnContents] opens with the t key, and
// [Contents.OnPick] closes:
//
//	m.doc.OnContents(m.popover.Toggle)
//	m.doc.Contents().Levels(2, 3).OnPick(func(markdown.Heading) tea.Cmd { return m.popover.Close() })
//
// For something else than a list, such as the name of the section in a status bar or a menu
// of them, there are [View.Headings], [View.Section] and [View.GoTo]. A program with a list
// of its own needs no more than those. To show the section on the view's border as the text
// scrolls:
//
//	m.doc.Boxed(true).TitleFunc(func() string {
//		at, _ := m.doc.Section()
//		return at.Text
//	})
//
// [View.Path] has the headings around the section too, for breadcrumbs.
//
// # Links
//
// A click on a link, or the enter key once [ or ] went to it, follows it. A link to a
// heading, such as "#install", scrolls there. For any other, the view sends a [LinkMsg], or
// runs [View.OnLink], and the program opens a browser or another document:
//
//	case markdown.LinkMsg:
//		if page, section, _ := strings.Cut(msg.URL, "#"); strings.HasSuffix(page, ".md") {
//			m.doc.SetText(m.read(page)).GoTo(section)
//		}
//
// The links to the web are hyperlinks in the terminal too, where it has those. A LinkMsg can
// have any URL, such as one to a file or a program, so check its scheme before opening one
// from a document that isn't yours.
//
// # Text that changes
//
// [View.SetText] shows another document, from its top. [View.Refresh] shows another version
// of the same one, such as that of a file which was saved, or of what's typed in an editor
// beside it. The text then stays where it was. [View.Append] adds to the end, for text that
// comes in bit by bit, and [View.Follow] keeps the end in sight. Parts that didn't change
// aren't worked out again.
//
// # In a list or a dialog
//
// The view asks for as much height as the document needs. In a [bloom.List], for example of
// the messages in a chat, or in a [bloom.Auto] slot, all of it shows, and the wheel goes to
// what's around it. Such a view has no use for a scrollbar or the focus, and leaves the
// selection to the list:
//
//	markdown.New(text).HideScrollbar(true).Selectable(false).Blur()
//
// # Blocks of the program's own
//
// [View.Render] draws some of the blocks in another way, such as an image with a
// [bloom.Picture], or code in a language for diagrams as one.
//
// [View.Highlighter] colors the code. By default,
// [bloomfx.dev/petals/content/code/lang] does.
//
// # Looks
//
// [View.Look] is [Rich], with colored headings, or [Plain], with bold and underlined text
// alone. [View.MaxWidth] keeps the lines short in a wide window. For anything else, change
// what [StylesFor] returns, and give it to [View.Styles] or [View.StylesFunc]. The list in
// the contents has styles too, through [Contents.List].
//
// # Mouse
//
// The wheel and the scrollbar scroll. A click follows a link, copies a block of code with
// the button at its top, or goes to a heading in the contents. A drag selects text.
//
// # Keys
//
// The view's bindings are in [DefaultKeyMap], with these IDs:
//
//	markdown.up            up, k           scroll by a line
//	markdown.down          down, j
//	markdown.page-up       pgup, b         scroll by a screen
//	markdown.page-down     pgdown, f, space
//	markdown.half-up       ctrl+u, u       scroll by half of one
//	markdown.half-down     ctrl+d, d
//	markdown.top           home, g         go to the start
//	markdown.bottom        end, G          go to the end
//	markdown.next-section  }               go to the next heading
//	markdown.prev-section  {               go to the one before
//	markdown.next-link     ]               go to the next link or block of code
//	markdown.prev-link     [               go to the one before
//	markdown.follow        enter           follow the link
//	markdown.find          /, ctrl+f       open the find bar
//	markdown.next          n               go to the next match
//	markdown.prev          N               go to the one before
//	markdown.copy          y               copy the code or the link that ] went to, or the document
//	markdown.copy-all      Y               copy the document
//	markdown.contents      t               open the contents and go there, or close them
//	markdown.clear         esc             end the search, and leave the link
//	markdown.leave         esc             go from the contents back to the text
//
// The find bar has the keys of the one in [bloomfx.dev/petals/content/code] (see
// [code.FindKeyMap] and [View.FindKeyMap]), and the contents those of a
// [bloomfx.dev/petals/collection/list], such as / for a filter.
//
// The bindings are on the nodes of the view and its contents, and [bloom.Root.Update]
// routes keys to them. Pass every other message to [View.Update].
package markdown
