// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//nolint:goconst // Keys are clearest by their names.
package vim

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// command is what the keys pressed so far say to do.
type command struct {
	reg rune   // the register, or 0
	n   int    // how many times, or 0 if that wasn't said
	op  string // the operator, or empty
	// key is the motion, the text object or the command. It's "line" for an operator
	// that's doubled. arg is the character after it, for those that take one.
	key, arg string
	counts   []int // which of the keys were a count
}

// times returns how often to do the command.
func (c *command) times() int { return max(c.n, 1) }

type status uint8

const (
	unfinished status = iota
	finished
	invalid
)

var operators = []string{"d", "c", "y", ">", "<", "gu", "gU", "g~", "gc"}

const (
	maxCount = 100_000
	// takesArg are the keys that any character can follow.
	takesArg = "fFtTrm'`q@"
)

// parse reads the keys pressed since the last command.
func parse(keys []string, visual bool) (c command, st status) {
	total := 0 // the count before the operator
	for i := 0; i < len(keys); {
		k := keys[i]
		i++
		switch {
		case k == `"`:
			if i == len(keys) {
				return c, unfinished
			}
			c.reg, _ = utf8.DecodeRuneInString(keys[i])
			i++
			continue
		case len(k) == 1 && (k[0] >= '1' && k[0] <= '9' || k == "0" && c.n > 0):
			c.n = min(c.n*10+int(k[0]-'0'), maxCount)
			c.counts = append(c.counts, i-1)
			continue
		}
		switch {
		case len(k) == 1 && strings.Contains(takesArg, k):
			if i == len(keys) {
				return c, unfinished
			}
			c.key, c.arg = k, keys[i]
			i++
			switch {
			case c.arg == "enter":
				c.arg = "\n"
			case c.arg == "tab":
				c.arg = "\t"
			case utf8.RuneCountInString(c.arg) != 1 && !isCluster(c.arg):
				return c, invalid
			}
		case k == "g" || k == "z" || k == "[" || k == "]" || (k == "i" || k == "a") && (visual || c.op != ""):
			if i == len(keys) {
				return c, unfinished
			}
			c.key = k + keys[i]
			i++
		default:
			c.key = k
		}
		if c.op == "" && !visual && slices.Contains(operators, c.key) {
			c.op, c.key = c.key, ""
			total, c.n = c.n, 0
			continue
		}
		if c.op != "" && (c.key == c.op || c.key == c.op[len(c.op)-1:]) {
			c.key = "line"
		}
		if total > 0 {
			c.n = min(total*max(c.n, 1), maxCount)
		}
		if i != len(keys) {
			return c, invalid
		}
		return c, finished
	}
	return c, unfinished
}

// isCluster reports whether s is a character of several runes, and not the name of a
// key.
func isCluster(s string) bool { return s != "" && s[0] >= utf8.RuneSelf }
