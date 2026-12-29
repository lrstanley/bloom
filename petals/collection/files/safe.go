// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"fmt"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Clean returns s, which can come from anywhere, as text that is safe to show
// and that hides nothing. A control character becomes its symbol, such as "␛"
// for escape, so no terminal command or style in s has an effect. A character
// that reorders the text around it, or that can't be seen, becomes its code,
// such as "<U+202E>". Bytes that aren't UTF-8 become "�".
//
// Line breaks and tabs become symbols too, so the result is always one line.
func Clean(s string) string { return clean(s, false) }

// clean is Clean, which with lines set leaves line breaks and tabs as they are.
func clean(s string, lines bool) string {
	if plain(s, lines) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 16)
	for i, r := range s {
		switch {
		case lines && (r == '\n' || r == '\t'):
			b.WriteRune(r)
		case lines && r == '\r' && strings.HasPrefix(s[i+1:], "\n"):
			// The end of a line of a file from Windows.
		case r < 0x20:
			b.WriteRune('\u2400' + r)
		case r == 0x7f:
			b.WriteRune('\u2421')
		case deceives(r):
			fmt.Fprintf(&b, "<U+%04X>", r)
		default:
			b.WriteRune(r) // utf8.RuneError for a byte that isn't UTF-8
		}
	}
	return b.String()
}

// plain reports whether clean would leave s as it is. Nearly all text is.
func plain(s string, lines bool) bool {
	for i, r := range s {
		switch {
		case r >= 0x20 && r < 0x7f, lines && (r == '\n' || r == '\t'):
		case r < 0xa0, deceives(r):
			return false
		case r == utf8.RuneError:
			if _, n := utf8.DecodeRuneInString(s[i:]); n == 1 {
				return false
			}
		}
	}
	return true
}

// deceives reports whether r makes text look like other text: a C1 control
// character, which some terminals take as a command, one that changes the
// direction of the text, or one that can't be seen. Those that join letters and
// emoji are left alone, because ordinary text needs them.
func deceives(r rune) bool {
	switch {
	case r < 0x80:
		return false
	case r < 0xa0,
		r == 0x200b, r == 0xfeff, // spaces without a width
		r == 0x2028, r == 0x2029, // breaks that only some programs make
		r >= 0x2060 && r <= 0x2064,
		r >= 0xe0000 && r <= 0xe007f: // tags, which can spell out hidden text
		return true
	}
	return unicode.Is(unicode.Bidi_Control, r)
}

// Sensitive reports whether e is likely to hold a secret, going by its name: a
// private key, a password store, a .env file, the credentials of a well-known
// tool, or a shell's history. It is what [Model.Conceal] uses unless told
// otherwise. It can't know every such file, so don't rely on it to keep one
// from being read.
func Sensitive(e Entry) bool {
	if sensitive(e.Path) {
		return true
	}
	return e.Link != "" && sensitive(strings.ReplaceAll(e.Link, `\`, "/"))
}

func sensitive(p string) bool {
	p = strings.ToLower(p)
	name := path.Base(p)
	switch name {
	case ".env", ".envrc", ".netrc", "_netrc", ".pgpass", ".my.cnf", ".npmrc", ".pypirc", ".htpasswd",
		".git-credentials", ".vault-token", "credentials", "credentials.json", "kubeconfig",
		"shadow", "gshadow", "secring.gpg", ".python_history", ".psql_history", ".mysql_history":
		return true
	case ".env.example", ".env.sample", ".env.template":
		return false
	}
	switch path.Ext(name) {
	case ".env", ".pem", ".key", ".p12", ".pfx", ".jks", ".keystore", ".kdbx", ".ppk", ".tfstate", ".ovpn":
		return true
	case ".pub":
		return false
	}
	for _, key := range []string{"id_rsa", "id_dsa", "id_ecdsa", "id_ed25519"} {
		if strings.HasPrefix(name, key) {
			return true
		}
	}
	return strings.HasPrefix(name, ".env.") ||
		strings.HasSuffix(name, "sh_history") || strings.HasSuffix(name, ".tfstate.backup") ||
		strings.Contains("/"+p, "/.gnupg/") || strings.Contains("/"+p, "/.password-store/") ||
		strings.HasSuffix("/"+p, "/.docker/config.json") || strings.HasSuffix("/"+p, "/.kube/config")
}
