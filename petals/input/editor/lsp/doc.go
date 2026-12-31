// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package lsp has an [editor.Editor] use a language server, such as gopls, for
// completions, problems, what's at the caret or under the mouse, how a function is called,
// what the names are, definitions and formatting. It needs nothing but the server's program.
//
//	server, err := lsp.Start(lsp.Config{Command: []string{"gopls"}, Dir: root})
//	...
//	m.file = server.Open("/src/main.go", "go")
//	m.edit = editor.New(text)
//
// Return [File.Init] from the model's Init, and give [File.Update] every message. That's
// all: once the server is ready, the file sets the editor's [editor.Assist], and it shows
// the problems that the server finds.
//
//	case tea.Msg:
//		cmd := m.file.Update(msg, m.edit)
//
// Close the file when it's no longer edited, and the server before the program ends.
//
// Some servers say what the names are only if they're told to. For gopls, that's the option
// "semanticTokens" in [Config.Options].
//
// # In the program itself
//
// [Local] uses a server that's a part of the program. For a language that only the program
// has, the functions of an [editor.Assist] are simpler than a server, and need none of
// this package. [File.With] uses such functions together with a server.
//
// # Other requests
//
// Servers can do more than an editor shows, such as renaming or listing what's in a file.
// [Server.Call] sends any request, and [Config.Notify] gets what the server says on its
// own. They take and return the types of the [protocol] as JSON.
//
// # Safety
//
// A server is a program that runs with the rights of the user, and many run code of the
// project that they look at. Start one only for a project that the user trusts. This
// package never changes files for a server: it turns down the requests that would.
//
// [protocol]: https://microsoft.github.io/language-server-protocol/
package lsp
