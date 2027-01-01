// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package highlight colors the text of files by their syntax, for the previews of the
// examples.
package highlight

import (
	"strings"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// New returns a function that styles the text of a file by its syntax,
// in the colors of t. It runs in commands, several at once.
func New(t *style.Theme) func(name, text string) string {
	//nolint:exhaustive // the rest is plain
	styles := map[chroma.TokenType]lipgloss.Style{
		chroma.Comment:         t.Muted().Italic(true),
		chroma.Keyword:         t.ToneText(style.Primary),
		chroma.KeywordType:     t.ToneText(style.Info),
		chroma.NameFunction:    t.ToneText(style.Info),
		chroma.NameTag:         t.ToneText(style.Primary),
		chroma.NameAttribute:   t.ToneText(style.Info),
		chroma.LiteralString:   t.ToneText(style.Success),
		chroma.LiteralNumber:   t.ToneText(style.Warning),
		chroma.GenericHeading:  t.Heading(),
		chroma.GenericStrong:   t.Text().Bold(true),
		chroma.GenericEmph:     t.Text().Italic(true),
		chroma.GenericInserted: t.ToneText(style.Success),
		chroma.GenericDeleted:  t.ToneText(style.Danger),
	}
	return func(name, text string) string {
		lexer := lexers.Match(name)
		if lexer == nil {
			return text
		}
		tokens, err := lexer.Tokenise(nil, text)
		if err != nil {
			return text
		}
		var b strings.Builder
		for tok := range tokens.Stdlib() {
			st, ok := styles[tok.Type]
			for _, more := range []chroma.TokenType{tok.Type.SubCategory(), tok.Type.Category()} {
				if !ok {
					st, ok = styles[more]
				}
			}
			for i, part := range strings.Split(tok.Value, "\n") {
				if i > 0 {
					b.WriteByte('\n')
				}
				if part != "" && ok {
					part = st.Render(part)
				}
				b.WriteString(part)
			}
		}
		return strings.TrimSuffix(b.String(), "\n") // which some lexers add
	}
}
