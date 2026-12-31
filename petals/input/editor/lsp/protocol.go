// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//nolint:goconst // The names of the protocol are clearest where they're used.
package lsp

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/input/editor"
)

// formats are how the editor takes text that's said about the code, the best first.
var formats = []string{"markdown", "plaintext"}

// capabilities are what the editor can do with what a server says.
var capabilities = map[string]any{
	"general": map[string]any{"positionEncodings": []string{utf8Columns, utf16Columns}},
	"window":  map[string]any{"workDoneProgress": false},
	"workspace": map[string]any{
		"applyEdit": false, "configuration": true, "workspaceFolders": true,
	},
	"textDocument": map[string]any{
		"synchronization": map[string]any{"didSave": true},
		"completion": map[string]any{
			"contextSupport": true,
			"completionItem": map[string]any{
				"snippetSupport": false, "documentationFormat": formats,
				"insertReplaceSupport": true, "labelDetailsSupport": true, "preselectSupport": true,
			},
		},
		"hover": map[string]any{"contentFormat": formats},
		"signatureHelp": map[string]any{"contextSupport": true, "signatureInformation": map[string]any{
			"documentationFormat": formats, "activeParameterSupport": true,
			"parameterInformation": map[string]any{"labelOffsetSupport": true},
		}},
		"definition": map[string]any{"linkSupport": true},
		"formatting": map[string]any{},
		"semanticTokens": map[string]any{
			"requests": map[string]any{"full": true}, "formats": []string{"relative"},
			"tokenTypes": tokenTypes, "tokenModifiers": []string{readonly, "deprecated", "defaultLibrary"},
			"overlappingTokenSupport": false, "multilineTokenSupport": false, "augmentsSyntaxTokens": true,
		},
		"publishDiagnostics": map[string]any{"versionSupport": true, "tagSupport": map[string]any{"valueSet": []int{1, 2}}},
	},
}

// tokenTypes are the names that a server is asked for. The rest, such as strings, the
// highlighter knows, and it knows more of them.
var tokenTypes = []string{
	"namespace", "type", "class", "enum", "interface", "struct", "typeParameter", "parameter", "variable", "property",
	"enumMember", "event", "function", "method", "macro", "decorator",
}

// readonly is what a variable is that can't be changed.
const readonly = "readonly"

const (
	utf8Columns  = "utf-8"
	utf16Columns = "utf-16"
)

type initialized struct {
	Capabilities serverCapabilities `json:"capabilities"`
}

type serverCapabilities struct {
	PositionEncoding   string          `json:"positionEncoding"`
	TextDocumentSync   json.RawMessage `json:"textDocumentSync"`
	HoverProvider      json.RawMessage `json:"hoverProvider"`
	DefinitionProvider json.RawMessage `json:"definitionProvider"`
	Formatting         json.RawMessage `json:"documentFormattingProvider"`
	SemanticTokens     *struct {
		Legend struct {
			TokenTypes     []string `json:"tokenTypes"`
			TokenModifiers []string `json:"tokenModifiers"`
		} `json:"legend"`
		Full json.RawMessage `json:"full"`
	} `json:"semanticTokensProvider"`
	CompletionProvider *struct {
		TriggerCharacters []string `json:"triggerCharacters"`
	} `json:"completionProvider"`
	SignatureProvider *struct {
		TriggerCharacters []string `json:"triggerCharacters"`
	} `json:"signatureHelpProvider"`
}

// abilities are what a server can do.
type abilities struct {
	utf16                                   bool
	parts                                   bool // it takes changes, instead of all of the text
	hover, definition, formatting, complete bool
	signatures                              bool
	triggers, signatureTriggers             string

	// tokens are what the types of tokens are, by their number in what the server sends,
	// and fixed is the bit of the modifier for what can't be changed. Without tokens, the
	// server has none.
	tokens []syntax.Kind
	fixed  int
}

// on reports whether an option is set, which is either true or has options of its own.
func on(raw json.RawMessage) bool {
	s := string(raw)
	return s != "" && s != "null" && s != "false"
}

func (c serverCapabilities) abilities() abilities {
	a := abilities{
		utf16: c.PositionEncoding != utf8Columns, hover: on(c.HoverProvider), definition: on(c.DefinitionProvider),
		formatting: on(c.Formatting), complete: c.CompletionProvider != nil,
	}
	const parts = 2
	var sync struct {
		Change int `json:"change"`
	}
	if json.Unmarshal(c.TextDocumentSync, &sync.Change) != nil {
		_ = json.Unmarshal(c.TextDocumentSync, &sync)
	}
	a.parts = sync.Change == parts
	if t := c.SemanticTokens; t != nil && on(t.Full) {
		for _, name := range t.Legend.TokenTypes {
			kind := syntax.Plain
			if slices.Contains(tokenTypes, name) {
				kind = syntax.KindOf(name)
			}
			a.tokens = append(a.tokens, kind)
		}
		if i := slices.Index(t.Legend.TokenModifiers, readonly); i >= 0 {
			a.fixed = 1 << i
		}
	}
	if a.complete {
		a.triggers = strings.Join(c.CompletionProvider.TriggerCharacters, "")
	}
	if p := c.SignatureProvider; p != nil {
		a.signatures, a.signatureTriggers = true, strings.Join(p.TriggerCharacters, "")
	}
	return a
}

// lineTokens turns the tokens of a server, which are five numbers each, into those of each
// line of t.
func (a *abilities) lineTokens(t lines, data []int) [][]syntax.Token {
	const size = 5
	out := make([][]syntax.Token, t.Len())
	line, col := 0, 0
	for ; len(data) >= size; data = data[size:] {
		if data[0] != 0 {
			line, col = line+data[0], 0
		}
		col += data[1]
		kind := syntax.Plain
		if i := data[3]; i >= 0 && i < len(a.tokens) {
			kind = a.tokens[i]
		}
		if line < 0 || line >= len(out) || kind == syntax.Plain {
			continue
		}
		if kind == syntax.Variable && data[4]&a.fixed != 0 {
			kind = syntax.Constant
		}
		from, to := a.from(t, position{line, col}), a.from(t, position{line, col + data[2]})
		out[line] = append(out[line], syntax.Token{Start: from.Col, End: to.Col, Kind: kind})
	}
	return out
}

type position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type span struct {
	Start position `json:"start"`
	End   position `json:"end"`
}

type textEdit struct {
	Range   *span  `json:"range,omitempty"`
	Insert  *span  `json:"insert,omitempty"`
	NewText string `json:"newText"`
}

// lines is a text to find positions in.
type lines interface {
	Len() int
	Text(i int) string
}

// from turns a position of the protocol, whose columns may count UTF-16, into the
// editor's.
func (a *abilities) from(t lines, p position) bloom.Pos {
	out := bloom.Pos{Line: max(p.Line, 0), Col: max(p.Character, 0)}
	if out.Line >= t.Len() {
		return bloom.Pos{Line: max(t.Len()-1, 0), Col: len(t.Text(t.Len() - 1))}
	}
	s := t.Text(out.Line)
	if a.utf16 {
		out.Col = fromUTF16(s, out.Col)
	}
	out.Col = min(out.Col, len(s))
	return out
}

func (a *abilities) to(t lines, p bloom.Pos) position {
	if a.utf16 {
		s := t.Text(p.Line)
		p.Col = toUTF16(s[:min(p.Col, len(s))])
	}
	return position{p.Line, p.Col}
}

// toUTF16 returns how many units s has in UTF-16.
func toUTF16(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 0xFFFF { // it takes two
			n++
		}
	}
	return n
}

// fromUTF16 returns the byte that the unit n of s is at.
func fromUTF16(s string, n int) int {
	for i, r := range s {
		if n <= 0 {
			return i
		}
		n--
		if r > 0xFFFF {
			n--
		}
	}
	return len(s)
}

type published struct {
	URI         string       `json:"uri"`
	Version     *int         `json:"version"`
	Diagnostics []diagnostic `json:"diagnostics"`
}

type diagnostic struct {
	Range    span            `json:"range"`
	Severity int             `json:"severity"`
	Code     json.RawMessage `json:"code"`
	Source   string          `json:"source"`
	Message  string          `json:"message"`
	Tags     []int           `json:"tags"`
}

func (a *abilities) diagnostic(t lines, d *diagnostic) code.Diagnostic {
	out := code.Diagnostic{
		From: a.from(t, d.Range.Start), To: a.from(t, d.Range.End), Message: d.Message, Source: d.Source,
		Code: strings.Trim(string(d.Code), `"`), Tone: style.Danger,
	}
	if out.Code == "null" {
		out.Code = ""
	}
	tones := []style.Tone{style.Danger, style.Danger, style.Warning, style.Info, style.Neutral}
	if d.Severity > 0 && d.Severity < len(tones) {
		out.Tone = tones[d.Severity]
	}
	for _, t := range d.Tags {
		out.Unused, out.Deprecated = out.Unused || t == 1, out.Deprecated || t == 2
	}
	return out
}

// markup is text that a server says, in one of the forms that the protocol has for it: a
// string, an object with one, or a list of both.
type markup string

// UnmarshalJSON implements [json.Unmarshaler].
func (m *markup) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*m = markup(s)
		return nil
	}
	var list []markup
	if json.Unmarshal(b, &list) == nil {
		parts := make([]string, len(list))
		for i, p := range list {
			parts[i] = string(p)
		}
		*m = markup(strings.Join(parts, "\n\n"))
		return nil
	}
	var o struct {
		Value string `json:"value"`
	}
	err := json.Unmarshal(b, &o)
	*m = markup(o.Value)
	return err
}

type completionItem struct {
	Label        string `json:"label"`
	LabelDetails struct {
		Detail      string `json:"detail"`
		Description string `json:"description"`
	} `json:"labelDetails"`
	Kind          int        `json:"kind"`
	Detail        string     `json:"detail"`
	Documentation markup     `json:"documentation"`
	SortText      string     `json:"sortText"`
	FilterText    string     `json:"filterText"`
	Preselect     bool       `json:"preselect"`
	InsertText    string     `json:"insertText"`
	TextEdit      *textEdit  `json:"textEdit"`
	Additional    []textEdit `json:"additionalTextEdits"`
}

// kinds are the kinds of completions, in the order of the protocol.
var kinds = [...]syntax.Kind{
	0, syntax.Plain, syntax.Function, syntax.Function, syntax.Function, syntax.Variable, syntax.Variable,
	syntax.Type, syntax.Type, syntax.Plain, syntax.Variable, syntax.Constant, syntax.Constant, syntax.Type,
	syntax.Keyword, syntax.Plain, syntax.Constant, syntax.String, syntax.Plain, syntax.String, syntax.Constant,
	syntax.Constant, syntax.Type, syntax.Plain, syntax.Operator, syntax.Type,
}

// signatureHelp is the answer about a call. The parameter is that of the signature if it
// says so, or else the one for all of them.
type signatureHelp struct {
	Signatures []struct {
		Label         string `json:"label"`
		Documentation markup `json:"documentation"`
		Parameters    []struct {
			Label         json.RawMessage `json:"label"`
			Documentation markup          `json:"documentation"`
		} `json:"parameters"`
		ActiveParameter *int `json:"activeParameter"`
	} `json:"signatures"`
	ActiveSignature int  `json:"activeSignature"`
	ActiveParameter *int `json:"activeParameter"`
}

func (h *signatureHelp) signatures() editor.Signatures {
	out := editor.Signatures{Active: h.ActiveSignature, Param: 0}
	if out.Active < 0 || out.Active >= len(h.Signatures) {
		out.Active = 0
	}
	if h.ActiveParameter != nil {
		out.Param = *h.ActiveParameter
	}
	for i := range h.Signatures {
		s := &h.Signatures[i]
		if i == out.Active && s.ActiveParameter != nil {
			out.Param = *s.ActiveParameter
		}
		sig, from := editor.Signature{Label: s.Label, Doc: string(s.Documentation)}, 0
		for _, p := range s.Parameters {
			param := editor.Param{Doc: string(p.Documentation)}
			var at [2]int
			var name string
			if json.Unmarshal(p.Label, &at) == nil { // always UTF-16
				param.From, param.To = fromUTF16(s.Label, at[0]), fromUTF16(s.Label, at[1])
			} else if json.Unmarshal(p.Label, &name) == nil && name != "" {
				// They're in order, so a name that's also in another is found after that.
				if n := strings.Index(s.Label[from:], name); n >= 0 {
					param.From = from + n
					param.To = param.From + len(name)
				}
			}
			from = max(from, param.To)
			sig.Params = append(sig.Params, param)
		}
		out.All = append(out.All, sig)
	}
	return out
}

// location is a Location or a LocationLink.
type location struct {
	URI         string `json:"uri"`
	Range       span   `json:"range"`
	TargetURI   string `json:"targetUri"`
	TargetRange span   `json:"targetSelectionRange"`
}

// locations is one location, or a list of them.
type locations []location

// UnmarshalJSON implements [json.Unmarshaler].
func (l *locations) UnmarshalJSON(b []byte) error {
	var list []location
	if json.Unmarshal(b, &list) == nil {
		*l = list
		return nil
	}
	var one location
	err := json.Unmarshal(b, &one)
	*l = locations{one}
	return err
}

// common returns how many lines a and b share at their start and at their end.
func common(a, b lines) (head, tail int) {
	n := min(a.Len(), b.Len())
	for head < n && a.Text(head) == b.Text(head) {
		head++
	}
	for tail < n-head && a.Text(a.Len()-1-tail) == b.Text(b.Len()-1-tail) {
		tail++
	}
	return head, tail
}

func valid(s string) string { return strings.ToValidUTF8(s, string(utf8.RuneError)) }
