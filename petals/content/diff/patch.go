// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"fmt"
	"strconv"
	"strings"
)

// nowhere is the name that a patch has for a file that isn't there.
const nowhere = "/dev/null"

// noNewline is the line of a patch after one that has no newline.
const noNewline = `\ No newline at end of file`

// Parse reads the files of a patch, as git, diff -u and most other tools write them. It
// skips what isn't part of one, such as the message of a commit. The result is empty for a
// text without any. It's an error if a hunk is cut off, or has something else in it.
//
// It doesn't read the combined diffs of merges.
func Parse(patch string) ([]File, error) {
	p := parser{rest: patch}
	for p.next() {
		if err := p.line(); err != nil {
			return nil, fmt.Errorf("line %d: %w", p.at, err)
		}
	}
	return p.files, nil
}

type parser struct {
	files []File
	rest  string
	cur   string // the current line
	at    int    // its number

	open bool // whether the lines that follow can be of the last file's header
}

// next goes to the next line.
func (p *parser) next() bool {
	if p.rest == "" {
		return false
	}
	p.cur, p.rest, _ = strings.Cut(p.rest, "\n")
	p.at++
	return true
}

func (p *parser) file() *File { return &p.files[len(p.files)-1] }

// line reads a line outside of a hunk.
func (p *parser) line() error {
	line := strings.TrimSuffix(p.cur, "\r")
	if names, ok := strings.CutPrefix(line, "diff --git "); ok {
		before, after := gitNames(names)
		p.files = append(p.files, File{Old: before, New: after})
		p.open = true
		return nil
	}
	if strings.HasPrefix(line, "@@@ ") {
		return fmt.Errorf("the combined diff of a merge: %q", line)
	}
	if strings.HasPrefix(line, "@@ -") && len(p.files) > 0 {
		p.open = false
		return p.hunk(line)
	}
	if name, ok := strings.CutPrefix(line, "--- "); ok && strings.HasPrefix(p.rest, "+++ ") {
		p.next()
		p.names(name, strings.TrimSuffix(p.cur[len("+++ "):], "\r"))
		return nil
	}
	if p.open {
		p.header(line)
	}
	return nil
}

// names takes the names of the lines that start with "---" and "+++".
func (p *parser) names(before, after string) {
	if !p.open {
		p.files = append(p.files, File{})
	}
	before, after = unquote(before), unquote(after)
	f := p.file()
	f.Old, f.New = unprefix(before, after)
	p.open = false
}

// header reads a line of git's header.
func (p *parser) header(line string) {
	f := p.file()
	for _, h := range []struct {
		prefix string
		take   func(rest string)
	}{
		{"old mode ", func(s string) { f.OldMode = s }},
		{"new mode ", func(s string) { f.NewMode = s }},
		{"new file mode ", func(s string) { f.Old, f.NewMode = "", s }},
		{"deleted file mode ", func(s string) { f.New, f.OldMode = "", s }},
		{"rename from ", func(s string) { f.Old = unquote(s) }},
		{"rename to ", func(s string) { f.New = unquote(s) }},
		{"copy from ", func(s string) { f.Old, f.Copied = unquote(s), true }},
		{"copy to ", func(s string) { f.New, f.Copied = unquote(s), true }},
		{"index ", func(s string) {
			if _, mode, ok := strings.Cut(s, " "); ok {
				f.OldMode, f.NewMode = mode, mode
			}
		}},
		{"Binary files ", func(string) { f.Binary = true }},
		{"GIT binary patch", func(string) { f.Binary, p.open = true, false }},
	} {
		if rest, ok := strings.CutPrefix(line, h.prefix); ok {
			h.take(rest)
			return
		}
	}
}

// hunk reads a hunk, whose first line is head. Its numbers say how many lines follow.
func (p *parser) hunk(head string) error {
	h, before, after, ok := hunkHead(head)
	if !ok {
		return fmt.Errorf("not the start of a hunk: %q", head)
	}
	// Lines are at least a byte, so a hunk can't ask for more than there are.
	h.Lines = make([]Line, 0, min(before+after, len(p.rest)))
	for before > 0 || after > 0 {
		if !p.next() {
			return fmt.Errorf("the hunk ends early: %q", head)
		}
		l := Line{}
		op := byte(' ') // some tools and mails drop the space of an empty line
		if p.cur != "" && p.cur != "\r" {
			op, l.Text = p.cur[0], p.cur[1:]
		}
		switch op {
		case ' ':
			before, after = before-1, after-1
		case '-':
			l.Op, before = Removed, before-1
		case '+':
			l.Op, after = Added, after-1
		case '\\':
			p.unended(&h)
			continue
		default:
			return fmt.Errorf("not a line of a hunk: %q", p.cur)
		}
		if before < 0 || after < 0 {
			return fmt.Errorf("the hunk has more lines than it says: %q", head)
		}
		h.Lines = append(h.Lines, l)
	}
	if strings.HasPrefix(p.rest, `\ `) {
		p.next()
		p.unended(&h)
	}
	f := p.file()
	f.Hunks, f.Binary = append(f.Hunks, h), false
	return nil
}

// unended takes a line that says that the one before has no newline.
func (p *parser) unended(h *Hunk) {
	if n := len(h.Lines); n > 0 {
		h.Lines[n-1].NoNewline = true
	}
}

// hunkHead reads a line such as "@@ -41,7 +41,8 @@ func main() {".
func hunkHead(s string) (h Hunk, before, after int, ok bool) {
	nums, section, ok := strings.Cut(strings.TrimPrefix(s, "@@ -"), " @@")
	was, is, both := strings.Cut(nums, " +")
	if !ok || !both {
		return h, 0, 0, false
	}
	span := func(s string) (start, count int, ok bool) {
		at, n, counted := strings.Cut(s, ",")
		count = 1
		start, err := strconv.Atoi(at)
		if err == nil && counted {
			count, err = strconv.Atoi(n)
		}
		const most = 1 << 30
		return start, count, err == nil && start >= 0 && count >= 0 && (start > 0 || count == 0) && start < most && count < most
	}
	var okA, okB bool
	h.Old, before, okA = span(was)
	h.New, after, okB = span(is)
	h.Section = strings.TrimSpace(section)
	return h, before, after, okA && okB
}

// gitNames returns the names of a line that starts with "diff --git". They're not always
// clear, since names can have spaces, but then other lines say them too.
func gitNames(s string) (before, after string) {
	if strings.HasPrefix(s, `"`) || strings.HasSuffix(s, `"`) {
		if i := quoted(s); i > 0 && i < len(s) {
			before, after = s[:i], s[i+1:]
		} else if i = strings.Index(s, ` "`); i > 0 {
			before, after = s[:i], s[i+1:]
		}
	} else if n := len(s) / 2; n > 0 && s[n] == ' ' {
		before, after = s[:n], s[n+1:] // the same name twice
	} else {
		before, after, _ = strings.Cut(s, " ")
	}
	return unprefix(unquote(before), unquote(after))
}

// quoted returns how long the string in quotes at the start of s is, or 0 if there's none.
func quoted(s string) int {
	if !strings.HasPrefix(s, `"`) {
		return 0
	}
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return 0
}

// unprefix removes what git puts before names, such as "a/" and "b/", and returns "" for a
// file that isn't there.
func unprefix(before, after string) (was, is string) {
	has := func(s string, letters string) bool {
		return s == nowhere || len(s) > 2 && s[1] == '/' && strings.IndexByte(letters, s[0]) >= 0
	}
	const letters = "abciwo12" // see diff.mnemonicPrefix in git-config(1)
	if has(before, letters) && has(after, letters) && (before == nowhere || after == nowhere || before[0] != after[0]) {
		before, after = drop(before), drop(after)
	}
	if before == nowhere {
		before = ""
	}
	if after == nowhere {
		after = ""
	}
	return before, after
}

func drop(s string) string {
	if s == nowhere {
		return s
	}
	return s[2:]
}

// unquote returns a name as it is, without the quotes git puts around one with special
// characters, and without the time that diff puts after it.
func unquote(s string) string {
	n := quoted(s)
	if n == 0 {
		s, _, _ = strings.Cut(s, "\t")
		return s
	}
	var b strings.Builder
	for i := 1; i < n-1; i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		i++
		if at := strings.IndexByte("abtnvfr", s[i]); at >= 0 {
			b.WriteByte("\a\b\t\n\v\f\r"[at])
			continue
		}
		if i+3 <= n-1 {
			if c, err := strconv.ParseUint(s[i:i+3], 8, 8); err == nil {
				b.WriteByte(byte(c))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// Patch returns the changes as a patch that git apply and patch read. hunks are the
// indexes of the hunks to put in it. Without any, it has all of them. It's empty for a file
// without changes.
//
// To stage a hunk, pipe its patch to git apply --cached. Add --reverse to unstage it, or
// use --reverse alone to undo it in the file.
func (f *File) Patch(hunks ...int) string {
	if f.Status() == Modified && !f.Binary && len(f.Hunks) == 0 && f.OldMode == f.NewMode {
		return ""
	}
	var b strings.Builder
	before, after := f.Old, f.New
	if before == "" {
		before = after
	}
	if after == "" {
		after = before
	}
	line := func(parts ...string) {
		for _, s := range parts {
			b.WriteString(s)
		}
		b.WriteByte('\n')
	}
	line("diff --git ", quote("a/"+before), " ", quote("b/"+after))
	mode := func(s string) string {
		if s == "" {
			return "100644"
		}
		return s
	}
	switch st := f.Status(); st {
	case Created:
		line("new file mode ", mode(f.NewMode))
	case Deleted:
		line("deleted file mode ", mode(f.OldMode))
	case Modified, Renamed, Copied:
		if f.OldMode != f.NewMode {
			line("old mode ", f.OldMode)
			line("new mode ", f.NewMode)
		}
		if st == Modified {
			break
		}
		verb := "rename"
		if st == Copied {
			verb = "copy"
		}
		line(verb, " from ", quote(before))
		line(verb, " to ", quote(after))
	}
	if f.Binary {
		line("Binary files differ")
		return b.String()
	}
	if len(f.Hunks) == 0 {
		return b.String()
	}
	side := func(name, prefix string) string {
		if name == "" {
			return nowhere
		}
		name = quote(prefix + name)
		if strings.Contains(name, " ") && name[0] != '"' {
			name += "\t" // as git ends one with a space
		}
		return name
	}
	line("--- ", side(f.Old, "a/"))
	line("+++ ", side(f.New, "b/"))
	if len(hunks) == 0 {
		for i := range f.Hunks {
			f.Hunks[i].write(&b, 0)
		}
		return b.String()
	}
	in := make(map[int]bool, len(hunks))
	for _, i := range hunks {
		in[i] = true
	}
	moved := 0 // how far the hunks that are left out would have moved the lines
	for i := range f.Hunks {
		if in[i] {
			f.Hunks[i].write(&b, moved)
			continue
		}
		added, removed := f.Hunks[i].Stat()
		moved += removed - added
	}
	return b.String()
}

func (h *Hunk) write(b *strings.Builder, moved int) {
	before, after := h.Counts()
	fmt.Fprintf(b, "@@ -%s +%s @@", lineRange(h.Old, before), lineRange(h.New+moved, after))
	if h.Section != "" {
		b.WriteString(" " + h.Section)
	}
	b.WriteByte('\n')
	for _, l := range h.Lines {
		b.WriteByte(" -+"[l.Op])
		b.WriteString(l.Text)
		b.WriteByte('\n')
		if l.NoNewline {
			b.WriteString(noNewline + "\n")
		}
	}
}

func lineRange(start, count int) string {
	if count == 1 {
		return strconv.Itoa(start)
	}
	return strconv.Itoa(start) + "," + strconv.Itoa(count)
}

// quote returns a name as git writes it, which is in quotes if it has special characters.
func quote(s string) string {
	plain := true
	for i := range len(s) {
		if c := s[i]; c < 0x20 || c >= 0x7f || c == '"' || c == '\\' {
			plain = false
		}
	}
	if plain {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for i := range len(s) {
		switch c := s[i]; {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c >= '\a' && c <= '\r':
			b.WriteByte('\\')
			b.WriteByte("abtnvfr"[c-'\a'])
		case c < 0x20 || c >= 0x7f:
			fmt.Fprintf(&b, `\%03o`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}
