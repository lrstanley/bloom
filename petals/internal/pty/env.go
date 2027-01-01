// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package pty

import (
	"runtime"
	"slices"
	"strings"
)

// host are the variables about the terminal that this program is in, and what it's in. A name
// that ends in "*" is for all that start with the rest. Those about what the user wants, such
// as NO_COLOR, aren't among them.
var host = []string{
	"TERM", "COLORTERM", "COLORFGBG", "COLUMNS", "LINES", "WINDOWID",
	"TERM_PROGRAM", "TERM_PROGRAM_VERSION", "TERM_SESSION_ID", "TERMINAL_EMULATOR",
	"LC_TERMINAL", "LC_TERMINAL_VERSION", "VTE_VERSION", "WT_SESSION", "WT_PROFILE_ID",
	"ALACRITTY_*", "GHOSTTY_*", "ITERM_*", "KITTY_*", "KONSOLE_*", "WEZTERM_*",
	"TMUX", "TMUX_PANE", "STY", "ZELLIJ*", "VSCODE_*",
}

// Env returns the variables for a program in a terminal of its own, made from those of this
// program, as of [os.Environ]. They're without those about the terminal that this program is
// in, say what the new one can do, and have text be UTF-8.
//
// The new terminal is an xterm, which programs know on any host. They ask it for the rest.
func Env(env []string) []string {
	out := slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.ContainsFunc(host, func(h string) bool {
			if prefix, ok := strings.CutSuffix(h, "*"); ok {
				return len(name) >= len(prefix) && same(name[:len(prefix)], prefix)
			}
			return same(name, h)
		})
	})
	out = append(out, "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=bloom")
	if runtime.GOOS == "windows" {
		return out
	}
	const ctype = "LC_CTYPE"
	name := ctype
	for _, n := range []string{"LC_ALL", ctype, "LANG"} { // the first that's set is used
		v := strings.ToLower(Lookup(out, n))
		if strings.Contains(v, "utf-8") || strings.Contains(v, "utf8") {
			return out
		}
		if v != "" {
			name = n
			break
		}
	}
	if name == "LANG" {
		name = ctype // only the characters, not the language
	}
	if runtime.GOOS == "darwin" { // it has no C.UTF-8
		return append(out, name+"=en_US.UTF-8")
	}
	return append(out, name+"=C.UTF-8")
}

// Lookup returns the value of a variable, or "" if env doesn't have it. If it's there more than
// once, it's the last that a process gets.
func Lookup(env []string, name string) string {
	for _, kv := range slices.Backward(env) {
		if k, v, ok := strings.Cut(kv, "="); ok && same(k, name) {
			return v
		}
	}
	return ""
}

// same reports whether two names are of the same variable.
func same(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
