// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lang

import (
	"encoding/json"
	"regexp"
	"strings"
	"sync"
)

// clue is something that code in a language has, and how much it says. What nearly only that
// language has counts for sure, which is [sure] or more.
type clue struct {
	of     *Language
	weight int
	re     string
}

const (
	// sure is how much is enough to go by. A lead is how much more that has to be than for
	// any other language.
	sure, lead = 4, 2
	// guessed is how much of a text is read, in bytes.
	guessed = 4096
)

// readyClue is a clue that's ready to be looked for.
type readyClue struct {
	clue

	re *regexp.Regexp
}

// clues are looked for on each line, which has no space around it. A language that's only
// ever a part of others, or that few people paste, isn't in it.
var clues = sync.OnceValue(func() []readyClue {
	list := []clue{
		{Go, 4, `^package \w+$|^func (\(\w+ \*?\w+(\[\w+\])?\) )?\w+(\[.*\])?\(.*\{$|^import \($|\berr != nil\b|^type \w+ (struct|interface) \{`},
		{Go, 4, `^func \w+\(.*\)? ?.*\{$`},
		{Go, 2, `\w+ := |\bfmt\.[A-Z]|^defer |\bchan \w|^go func\(|\bmake\(|^for .* range `},

		{Rust, 4, `\blet mut \w|^(pub(\(\w+\))? )?(async )?fn \w+.*(->|\{$)|^use (\w+::)+|\b(println|format|vec|panic|assert_eq)!|^#\[\w+|^impl\b.*\{$`},
		{Rust, 2, `^(pub )?(struct|enum|trait|mod) \w+|&mut \w|\b\w+::<|=> \{?$|\bSome\(|\bOk\(`},

		{Python, 4, `^(async )?def \w+\(.*(:|,|\($)$|^from [\w.]+ import |^elif .*:$|^if __name__ ==|^except( \w+.*)?:$`},
		{Python, 2, `^@\w+\.?\w*(\(.*\))?$|^class \w+(\(.*\))?:$|^import \w+( as \w+)?$|\bself\.|^(for|while|with|if|try|else)\b.*:$|\bprint\(|\bNone\b|\bf"`},

		{TypeScript, 4, `^(export )?(declare )?(interface|type) \w+(<.*>)?( =| \{| extends)|\b(const|let) \w+: \w|\w\??: (string|number|boolean|unknown|void)\b( [=|]|\[\]|[;,)=]|$)|^import type |\bas const\b|\): (Promise<|\w+ (=>|\{))`},
		{TypeScript, 2, `^export (const|function|class|default|async)|=> \{?$|\bconst \w+ = |===|^import .* from ['"]`},
		{JavaScript, 4, `\bconsole\.(log|error|warn)\(|^import .* from ['"]|\brequire\(['"]|^module\.exports|\bdocument\.\w+\(|^(export )?(default )?(async )?function\*? ?\w*\(.*\{$`},
		{JavaScript, 3, `^(export )?const [\w{}\[\], ]+ = |\) => |=> \{$|===|!==|\bawait \w|\bvar \w+ = `},

		{Java, 4, `^(public|private|protected) (static |final |abstract )*(class|interface|enum|record|void|[A-Z]\w*(<.*>)?|int|boolean) \w+.*[{;(]$|\bSystem\.(out|err)\.|^import (static )?(java|javax|org|com)\.|^@Override$|^package [\w.]+;$`},
		{CSharp, 4, `^using [A-Z][\w.]*;$|^namespace [\w.]+( \{|;)?$|\bConsole\.(Write|Read)|\{ get; (private |init |set;|\})|\basync Task\b`},
		{CSharp, 2, `^(public|private|internal|protected) |\bvar \w+ = new |\bstring\? `},
		{Kotlin, 4, `^(\w+ )*fun (<.*> )?[\w.]+\(.*\)?|^data class |\bval \w+(: \w+\??)? = |^(sealed|object|companion) `},
		{Swift, 4, `^import (SwiftUI|Foundation|UIKit)$|^(\w+ )*func \w+\(.*-> .*\{$|\bguard let |\bif let \w+ = |^@(State|Published|main|MainActor)\b|\bvar \w+: some `},
		{Swift, 2, `\blet \w+ = |\bvar \w+: \[?\w+`},

		{C, 4, `^#include <(stdio|stdlib|string|unistd|stdint|stdbool|errno|assert|ctype|math|time)\.h>|\bprintf\(".*\\n"|\bmalloc\(|^typedef (struct|enum|unsigned)`},
		{C, 2, `^#(include|define|ifdef|ifndef|endif|pragma)\b|^(static |const |unsigned )*(int|char|void|float|double|size_t) \*?\w+(\(.*\)? ?\{?|\[.*|.*;)$|\w->\w`},
		{CPP, 4, `\bstd::\w|^#include <(iostream|vector|string|map|memory|algorithm|utility|functional)>|^template ?<|\bcout <<|^using namespace |^class \w+.*\{$.*;|^(public|private):$|\bnullptr\b`},

		{Shell, 5, `^#!.*\b(ba|z|da)?sh$|^(if|while) \[\[? .*\]\]?; (then|do)$|^(fi|esac|done)$|^(export|readonly) [A-Z_]+=|^\$ \w|^sudo \w|^set -[eux]+`},
		{Shell, 4, `^(npm|npx|pnpm|yarn|bun) (install|i|run|add|test|ci|create|dev|build)\b|^(go|cargo|docker|kubectl|git|pip3?|brew|apt(-get)?|make|curl|wget|helm|terraform|systemctl|python3?|node|task) [\w./:@-]|^(cd|mkdir|cp|mv|rm|chmod|cat|ls|echo|source|grep|sed|tar|ssh|touch) [\w./~"'$-]+( |$)`},
		{Shell, 2, `^[A-Z_]+=\S*$|"\$\{?\w+\}?"|\w \| (grep|sed|awk|xargs|sort|head|tail|wc|jq|tee)\b|^\w+ .*&& \w+ |^\w[\w-]* .*--\w[\w-]*`},

		{Ruby, 4, `^require(_relative)? ['"]|^def (self\.)?\w+[?!]?(\(.*\))?$|^attr_(reader|accessor|writer) |\bdo \|.*\|$|^module [A-Z]\w*$|\.each\b.*\bdo\b`},
		{Ruby, 2, `^end$|^puts |^class [A-Z]\w*( < \w+)?$|@\w+ = |^unless `},
		{PHP, 6, `<\?php|^\$\w+ = .*;$|\$this->|^(public|private|protected) (static )?function |^use [A-Z]\w+\\`},
		{Lua, 4, `^local (function )?\w+.*|^function \w+[.:]\w+\(.*\)$|\bthen$|~= |\.\. "`},
		{Lua, 1, `^end\)?$|^return \w+$`},
		{Elixir, 5, `^defmodule |^defp? \w+.*\bdo$|^\|> `},
		{Haskell, 4, `^module [A-Z][\w.]* .*where$|^import qualified |^\w+ :: .*->|^data [A-Z]\w* = `},
		{Zig, 5, `@import\("|^(pub )?fn \w+\(.*\) !?\w+ \{$|^const \w+ = @|\bcatch \|`},
		{PowerShell, 7, `\| (Where|ForEach|Select|Sort)-Object|^(Get|Set|New|Remove|Write|Invoke|Import)-[A-Z]\w+|^\$\w+ = (Get|New)-|^param ?\($`},

		{SQL, 5, `(?i)^(select\b.*(\bfrom\b|,$|\*$|\w$)|insert into |update \w+ set\b|create (or replace )?(unique )?(table|index|view|function) |alter table |delete from |with \w+ as \()`},
		{SQL, 2, `(?i)^(select|from|where|order by|group by|left join|inner join|join|having|limit)\b`},

		{Diff, 8, `^diff --git |^@@ -\d+(,\d+)? \+\d+(,\d+)? @@|^(---|\+\+\+) [ab]/`},
		{HTML, 5, `(?i)^<(!doctype html|html|head|body|div|span|p|a|ul|li|script|style|table|form|button|input|h[1-6]|img|section|nav|main|header|footer)\b[^>]*>`},
		{HTML, 2, `^</\w+>$`},
		{XML, 5, `^<\?xml |^<\w+:\w+|\bxmlns(:\w+)?=`},
		{CSS, 5, `^(@media|@import|@keyframes|@font-face|:root)\b|^[.#][a-zA-Z][\w-]*([ ,:.>#][\w .,:>#()-]*)? \{$|^(a|body|html|h[1-6]|ul|li|p|button|input|table)([ ,:.>#][\w .,:>#()-]*)? \{$|^(margin|padding|display|color|background|font-size|font-family|width|height|border|position|flex|grid)(-[\w-]+)?: .*;$`},
		{Dockerfile, 5, `^FROM [\w./:-]+( AS \w+)?$|^(WORKDIR|ENTRYPOINT|EXPOSE|COPY|ENV|CMD|RUN) [\w\["./]`},
		{Makefile, 5, `^\.PHONY:|^[A-Z_]+ [:?]?= |\$\((\w+|shell .*)\)`},
		{HCL, 5, `^(resource|variable|provider|module|data|output|terraform|locals)( "[\w-]+")* \{$`},
		{Protobuf, 6, `^syntax = "proto\d";$|^message \w+ \{$|^rpc \w+\(`},
		{GraphQL, 5, `^(query|mutation|subscription|fragment) \w+.*\{$|^type \w+.*\{$.*|^\w+(\(.*\))?: \[?\w+!\]?!?$`},
		{TOML, 4, `^\[\[?[\w."-]+\]\]?$|^[\w-]+ = ("[^"]*"|\d+|true|false|\[.*)$`},
		{YAML, 4, `^(- )?[\w./-]+:( [^{;(]*)?$|^---$|^- [\w"'./{]`},
	}
	out := make([]readyClue, len(list))
	for i, c := range list {
		out[i].clue, out[i].re = c, regexp.MustCompile(c.re)
	}
	return out
})

// Guess returns the language that text seems to be in, or [Text] if it could be anything. It's
// for code without a name, such as a block of code in Markdown that doesn't say what it is. It
// reads only the start of a long text.
//
// Only the languages that are often seen are known, and a line or two often aren't enough to
// tell. Use [Detect] where there's a file, or the first line says it.
func Guess(text string) *Language {
	if l := Detect("", text); l != Text {
		return l
	}
	if text = strings.TrimSpace(text); len(text) > guessed {
		text = text[:guessed]
		// A line that's cut short says little, unless it's most of the text.
		if i := strings.LastIndexByte(text, '\n'); i >= guessed/2 {
			text = text[:i+1]
		}
	}
	text = strings.TrimSpace(text)
	if isJSON(text) {
		return JSON
	}
	scores, lines := map[*Language]int{}, 0
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		lines++
		seen := map[*Language]bool{} // a line counts for the clue that says the most
		for i := range clues() {
			if c := &clues()[i]; !seen[c.of] && c.re.MatchString(line) {
				scores[c.of] += c.weight
				seen[c.of] = true
			}
		}
	}
	// What's in TypeScript can be in JavaScript too, unless there are types, as in C++ and C.
	for of, in := range map[*Language]*Language{TypeScript: JavaScript, CPP: C} {
		if scores[of] > 0 && scores[in] > 0 {
			if has(text, of) {
				scores[of] += scores[in]
				delete(scores, in)
			} else {
				scores[in] += scores[of]
				delete(scores, of)
			}
		}
	}
	// Those of data are in many texts, so most lines have to be.
	for _, l := range []*Language{YAML, TOML} {
		if scores[l] < 3*lines || lines < 2 {
			delete(scores, l)
		}
	}
	best, next := Text, 0
	for _, l := range All() { // in order, so that the same text is always in the same one
		switch n := scores[l]; {
		case n > scores[best]:
			next, best = scores[best], l
		case n > next:
			next = n
		}
	}
	if n := scores[best]; n < sure || n-next < lead {
		return Text
	}
	return best
}

// has reports whether a line of text has a clue that only l has.
func has(text string, l *Language) bool {
	for i := range clues() {
		if c := &clues()[i]; c.of == l && c.weight >= sure {
			for line := range strings.Lines(text) {
				if c.re.MatchString(strings.TrimSpace(line)) {
					return true
				}
			}
		}
	}
	return false
}

// inJSON is what the start of an object or a list has in JSON.
var inJSON = regexp.MustCompile(`^(\[\s*)*\{\s*"[^"\n]*"\s*:|^\[\s*("[^"\n]*"|-?\d[\d.]*|true|false|null)\s*[,\]]`)

// isJSON reports whether text is an object or a list in JSON, or the start of one.
func isJSON(text string) bool {
	if text == "" || text[0] != '{' && text[0] != '[' {
		return false
	}
	return json.Valid([]byte(text)) || inJSON.MatchString(text)
}
