// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"path"
	"strings"

	"bloomfx.dev/petals/internal/safe"
)

// Clean returns s, which can come from anywhere, as text that is safe to show
// and that hides nothing. A control character becomes its symbol, such as "␛"
// for escape, so no terminal command or style in s has an effect. A character
// that reorders the text around it, or that can't be seen, becomes its code,
// such as "<U+202E>". Bytes that aren't UTF-8 become "�".
//
// Line breaks and tabs become symbols too, so the result is always one line.
func Clean(s string) string { return safe.Line(s) }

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
