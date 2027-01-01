// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package safe

import (
	"context"
	"errors"
	"io/fs"
	"testing"
)

func TestLine(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"naïve 日本.txt":     "naïve 日本.txt",
		"👩\u200d💻":         "👩\u200d💻",
		"a\nb":             "a␊b",
		"\x1b]0;x\x07":     "␛]0;x␇",
		"x\u202egnp.exe":   "x<U+202E>gnp.exe",
		"pay\u200bpal":     "pay<U+200B>pal",
		"\u009b31m":        "<U+009B>31m",
		"caf\xe9":          "caf\ufffd",
		"\x7f":             "␡",
		"a\U000e0041b.txt": "a<U+E0041>b.txt",
	} {
		if got := Line(in); got != want {
			t.Errorf("Line(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Lines("a\r\n\tb\rc"); got != "a\n\tb␍c" {
		t.Errorf("lines: %q", got)
	}
}

func TestStyled(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"\x1b[1ma\r\x1b[m\nb\r\nc\rd":               "\x1b[1ma\x1b[m\nb\nc␍d",
		"plain\x1b[2J\n\tb":                         "plain␛[2J\n\tb",
		"\x1b[1;38;2;1;2;3mfunc\x1b[m x\u202ey":     "\x1b[1;38;2;1;2;3mfunc\x1b[m x<U+202E>y",
		"\x1b[4:3mx\x1b]8;;https://a.b\x07y\x1b[mz": "\x1b[4:3mx␛]8;;https://a.b␇y\x1b[mz",
	} {
		if got := Styled(in); got != want {
			t.Errorf("Styled(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReason(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		err  error
		want string
	}{
		{context.DeadlineExceeded, "took too long to read"},
		{&fs.PathError{Op: "open", Path: "a", Err: fs.ErrNotExist}, "not found"},
		{&fs.PathError{Op: "open", Path: "a", Err: fs.ErrPermission}, "permission denied"},
		{&fs.PathError{Op: "read", Path: "a", Err: errors.New("is a directory")}, "is a directory"},
		{errors.New("no \x1b[31m\u202egnp"), "no ␛[31m<U+202E>gnp"},
	} {
		if got := Reason(tt.err); got != tt.want {
			t.Errorf("Reason(%q) = %q, want %q", tt.err, got, tt.want)
		}
	}
}
