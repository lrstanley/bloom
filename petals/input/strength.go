// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Strength is how hard a password is to guess, in five steps. They're the
// same steps as the scores of zxcvbn, from 0 to 4, so a score from one of its
// ports can be converted to a Strength.
type Strength uint8

const (
	VeryWeak Strength = iota
	Weak
	Fair
	Strong
	VeryStrong
)

var strengthNames = [...]string{"very weak", "weak", "fair", "strong", "very strong"}

// String returns the strength's name, such as "very weak".
func (s Strength) String() string {
	if int(s) < len(strengthNames) {
		return strengthNames[s]
	}
	return "strength(" + strconv.Itoa(int(s)) + ")"
}

// strengthBits are the bits of entropy that a password needs for each
// strength above [VeryWeak].
var strengthBits = [...]float64{30, 45, 65, 90}

// commonWords are parts of the passwords that are guessed first, in lower
// case and without digits standing in for letters.
var commonWords = []string{
	"password", "passwort", "passw", "qwerty", "qwertz", "azerty", "asdf", "zxcv",
	"letmein", "welcome", "iloveyou", "admin", "login", "master", "monkey", "dragon",
	"football", "baseball", "superman", "batman", "sunshine", "princess", "shadow",
	"secret", "changeme", "default", "trustno", "hello", "summer", "winter", "test", "user", "root",
}

// unleet turns digits and symbols that stand in for letters back into them.
var unleet = strings.NewReplacer("0", "o", "1", "i", "3", "e", "4", "a", "5", "s", "7", "t", "@", "a", "$", "s", "!", "i")

// EstimateStrength makes a rough guess of how strong value is, for
// [Secret.Strength]. It goes by the length and the kinds of characters.
// Repeats such as "aaa", runs such as "1234", and a few of the most common
// words count for little.
//
// It has no dictionary, so it rates a password made of names or less common
// words too high. For a better answer, use a port of zxcvbn.
func EstimateStrength(value string) Strength {
	bits := entropy(value)
	s := VeryWeak
	for int(s) < len(strengthBits) && bits >= strengthBits[s] {
		s++
	}
	return s
}

// entropy estimates how many bits of entropy value has, as the number of its
// characters that aren't easy to guess from those before them, times the bits
// that each is worth.
func entropy(value string) float64 {
	var lower, upper, digit, symbol, other bool
	n := 0.0
	var prev, step rune
	for _, r := range withoutCommon(value) {
		switch {
		case r == wordMark:
			n += 1.5 // about 10 bits, to guess which word it is
			prev, step = 0, 0
			continue
		case r >= 'a' && r <= 'z':
			lower = true
		case r >= 'A' && r <= 'Z':
			upper = true
		case r >= '0' && r <= '9':
			digit = true
		case r < unicode.MaxASCII:
			symbol = true
		default:
			other = true
		}
		// A character that goes on with a repeat or a run, such as the "c" of
		// "abc", adds little.
		d := r - prev
		if prev != 0 && (d == 0 || (d == 1 || d == -1) && (step == 0 || step == d)) {
			n += 0.25
		} else {
			n++
		}
		prev, step = r, d
	}

	pool := 0.0
	for _, k := range []struct {
		has  bool
		size float64
	}{{lower, 26}, {upper, 26}, {digit, 10}, {symbol, 33}, {other, 100}} {
		if k.has {
			pool += k.size
		}
	}
	// A common word on its own has no other characters to go by.
	return n * math.Log2(max(pool, 26))
}

// wordMark stands for a common word in what [withoutCommon] returns. It's a
// control character, which an input never lets in.
const wordMark = '\x00'

// withoutCommon returns s with each of the [commonWords] in it replaced by
// [wordMark], however it's capitalized and with digits for letters or not.
func withoutCommon(s string) string {
	// Only ASCII is folded, so that every byte keeps its place.
	s = strings.ToValidUTF8(s, "?")
	folded := unleet.Replace(strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s))
	var sb strings.Builder
	for i := 0; i < len(s); {
		if w := commonAt(folded[i:]); w > 0 {
			sb.WriteByte(wordMark)
			i += w
			continue
		}
		sb.WriteByte(s[i])
		i++
	}
	return sb.String()
}

// commonAt returns the length of the common word that s starts with, or 0.
func commonAt(s string) int {
	for _, w := range commonWords {
		if strings.HasPrefix(s, w) {
			return len(w)
		}
	}
	return 0
}
