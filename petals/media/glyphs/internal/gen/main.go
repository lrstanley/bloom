// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command gen writes the names of characters and of emoji for package glyphs. It
// downloads them from Unicode, in the versions below, checks the files against their
// SHA-256, and writes data/names.bz2 and data/emoji.bz2. Run it with go generate from
// package glyphs. It needs the bzip2 command, because package compress/bzip2 only
// reads.
//
// Both are kept small, because they're in the repository and in the programs that use
// them. Only the blocks in wanted are in names.bz2, and what can be worked out isn't in
// either.
//
// names.bz2 is lines of text, in the order of the code points:
//
//	=Box Drawing        a block starts
//	>2500               the code point of the next character
//	SOLIDUS;SLASH       a character, and its name before Unicode 2, if it had another
//
// A character without a code point before it is the one after the last. Characters
// that don't have a name of their own, such as controls, are left out.
//
// emoji.bz2 is lines of text too, in the order that keyboards show emoji in:
//
//	=Smileys & Emotion  a group starts
//	😀	grinning face;cheerful happy
//
// An emoji has its name after a tab, and then the words that it's found by which aren't
// in the name. In one that comes in skin tones, "~" is where the tone goes. "^" is too,
// and is U+FE0F without a tone.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// version is the version of Unicode. Keep it the same as that of package unicode,
// which tells what kind of character each is. annotations is the version of the
// keywords, in the locale data for that version of Unicode.
const (
	version     = "17.0.0"
	annotations = "48.0.0"
)

const (
	unicodeURL     = "https://www.unicode.org/Public/" + version + "/"
	annotationsURL = "https://raw.githubusercontent.com/unicode-org/cldr-json/" + annotations + "/cldr-json/"
)

var (
	characters = file{unicodeURL + "ucd/UnicodeData.txt", "2e1efc1dcb59c575eedf5ccae60f95229f706ee6d031835247d843c11d96470c"}
	ranges     = file{unicodeURL + "ucd/Blocks.txt", "c0edefaf1a19771e830a82735472716af6bf3c3975f6c2a23ffbe2580fbbcb15"}
	emoji      = file{unicodeURL + "emoji/emoji-test.txt", "1d8a944f88d7952f7ef7c5167fef3c67995bcae24543949710231b03a201acda"}
	keywords   = file{annotationsURL + "cldr-annotations-full/annotations/en/annotations.json", "f22083cb86dffb63a643d5bacb5d9899f82d2fa5d388ad4f3aed72184acef505"}
	// derived has those of the emoji that are made of several characters.
	derived = file{annotationsURL + "cldr-annotations-derived-full/annotationsDerived/en/annotations.json", "15c9457afa703a32dcc78d54626418a91e820fe0ddd67b7d491c4c4d9f5846ab"}
)

// wanted are the blocks to write: symbols, and the letters of Europe. The blocks of
// other scripts would be three quarters of the file. Those of emoji are in the other
// one.
var wanted = []string{
	"Basic Latin", "Latin-1 Supplement", "Latin Extended-A", "Latin Extended-B", "IPA Extensions",
	"Spacing Modifier Letters", "Combining Diacritical Marks", "Greek and Coptic", "Cyrillic",
	"Latin Extended Additional", "General Punctuation", "Superscripts and Subscripts", "Currency Symbols",
	"Combining Diacritical Marks for Symbols", "Letterlike Symbols", "Number Forms", "Arrows",
	"Mathematical Operators", "Miscellaneous Technical", "Control Pictures", "Optical Character Recognition",
	"Enclosed Alphanumerics", "Box Drawing", "Block Elements", "Geometric Shapes", "Miscellaneous Symbols",
	"Dingbats", "Miscellaneous Mathematical Symbols-A", "Supplemental Arrows-A", "Braille Patterns",
	"Supplemental Arrows-B", "Miscellaneous Mathematical Symbols-B", "Supplemental Mathematical Operators",
	"Miscellaneous Symbols and Arrows", "Supplemental Punctuation", "CJK Symbols and Punctuation",
	"Yijing Hexagram Symbols", "Halfwidth and Fullwidth Forms", "Specials", "Musical Symbols",
	"Mathematical Alphanumeric Symbols", "Mahjong Tiles", "Domino Tiles", "Playing Cards",
	"Enclosed Alphanumeric Supplement", "Ornamental Dingbats", "Alchemical Symbols",
	"Geometric Shapes Extended", "Supplemental Arrows-C", "Chess Symbols", "Symbols for Legacy Computing",
	"Symbols for Legacy Computing Supplement", "Miscellaneous Symbols Supplement",
}

type file struct{ url, sum string }

func main() {
	out := flag.String("out", "data", "the directory to write to")
	flag.Parse()
	if err := run(context.Background(), *out); err != nil {
		slog.Error("generating names", "error", err) //nolint:sloglint // a command's own logger.
		os.Exit(1)
	}
}

func run(ctx context.Context, out string) error {
	client := &http.Client{Timeout: time.Minute}
	var texts [5]string
	for i, f := range []file{characters, ranges, emoji, keywords, derived} {
		var err error
		if texts[i], err = f.fetch(ctx, client); err != nil {
			return err
		}
	}
	blocks, err := parseBlocks(texts[1])
	if err != nil {
		return err
	}
	names, err := writeNames(texts[0], blocks)
	if err != nil {
		return err
	}
	words, err := parseKeywords(texts[3], texts[4])
	if err != nil {
		return err
	}
	faces, err := writeEmoji(texts[2], words)
	if err != nil {
		return err
	}
	return errors.Join(
		compress(ctx, filepath.Join(out, "names.bz2"), names),
		compress(ctx, filepath.Join(out, "emoji.bz2"), faces),
	)
}

func compress(ctx context.Context, path string, text []byte) error {
	cmd := exec.CommandContext(ctx, "bzip2", "-9", "-c")
	cmd.Stdin, cmd.Stderr = bytes.NewReader(text), os.Stderr
	b, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("bzip2: %w", err)
	}
	return os.WriteFile(path, b, 0o644) //nolint:gosec // a source file.
}

func (f file) fetch(ctx context.Context, client *http.Client) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.url, http.NoBody)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: %s", f.url, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return "", err
	}
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != f.sum {
		return "", fmt.Errorf("%s: its checksum is %x, not the one it should have", f.url, sum)
	}
	return string(b), nil
}

type block struct {
	last uint64
	name string
}

// parseBlocks reads the blocks, such as "2500..257F; Box Drawing", in order.
func parseBlocks(text string) ([]block, error) {
	var out []block
	for line := range strings.Lines(text) {
		line, _, _ = strings.Cut(line, "#")
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		span, name, _ := strings.Cut(line, ";")
		_, last, ok := strings.Cut(span, "..")
		if !ok {
			return nil, fmt.Errorf("not a block: %q", line)
		}
		n, err := strconv.ParseUint(last, 16, 32)
		if err != nil {
			return nil, err
		}
		out = append(out, block{n, strings.TrimSpace(name)})
	}
	return out, nil
}

// writeNames returns the names of the characters, in the blocks they're in.
func writeNames(chars string, blocks []block) ([]byte, error) {
	var out bytes.Buffer
	in, next := "", uint64(0)
	for line := range strings.Lines(chars) {
		fields := strings.Split(line, ";")
		if len(fields) < 11 {
			return nil, fmt.Errorf("not a character: %q", line)
		}
		code, err := strconv.ParseUint(fields[0], 16, 32)
		if err != nil {
			return nil, err
		}
		name, old := fields[1], fields[10]
		if strings.HasPrefix(name, "<") {
			continue
		}
		for len(blocks) > 0 && code > blocks[0].last {
			blocks = blocks[1:]
		}
		if len(blocks) == 0 {
			return nil, errors.New("a character isn't in a block")
		}
		b := blocks[0].name
		if !slices.Contains(wanted, b) {
			continue
		}
		if b != in {
			in = b
			out.WriteString("=" + b + "\n")
		}
		if code != next {
			out.WriteString(">" + fields[0] + "\n")
		}
		next = code + 1
		out.WriteString(name)
		if old != "" && old != name {
			out.WriteString(";" + old)
		}
		out.WriteString("\n")
	}
	return out.Bytes(), nil
}

// variant is U+FE0F, which asks for the emoji rather than the character in one color.
const variant = "\ufe0f"

// parseKeywords returns the words that emoji are found by. Their keys have no variant,
// because the files leave it out of some.
func parseKeywords(texts ...string) (map[string][]string, error) {
	type entries struct {
		Annotations map[string]struct {
			Default []string `json:"default"`
		} `json:"annotations"`
	}
	out := map[string][]string{}
	for _, text := range texts {
		var f map[string]entries
		if err := json.Unmarshal([]byte(text), &f); err != nil {
			return nil, err
		}
		for _, e := range f {
			for k, v := range e.Annotations {
				out[strings.ReplaceAll(k, variant, "")] = v.Default
			}
		}
	}
	return out, nil
}

// tones are the characters that give an emoji a skin tone.
var tones = []string{"\U0001f3fb", "\U0001f3fc", "\U0001f3fd", "\U0001f3fe", "\U0001f3ff"}

// writeEmoji returns the emoji with their names and the rest of their words.
func writeEmoji(text string, words map[string][]string) ([]byte, error) {
	type face struct{ group, text, name string }
	var faces []face
	toned := map[string]bool{}   // every one with a tone
	plain := map[string]string{} // the one in the first tone, by its text without tones and variants
	group := ""
	for line := range strings.Lines(text) {
		if g, ok := strings.CutPrefix(line, "# group: "); ok {
			group = strings.TrimSpace(g)
			continue
		}
		points, rest, ok := strings.Cut(line, "; fully-qualified")
		if !ok {
			continue
		}
		var b strings.Builder
		for p := range strings.FieldsSeq(points) {
			r, err := strconv.ParseInt(p, 16, 32)
			if err != nil {
				return nil, err
			}
			b.WriteRune(rune(r))
		}
		// The rest is "# 😀 E1.0 grinning face".
		fields := strings.SplitN(strings.TrimSpace(rest), " ", 4)
		if len(fields) < 4 {
			return nil, fmt.Errorf("not an emoji: %q", line)
		}
		e, name := b.String(), fields[3]
		if !strings.Contains(name, "skin tone") {
			faces = append(faces, face{group, e, name})
			continue
		}
		toned[e] = true
		if strings.Contains(e, tones[0]) && !strings.ContainsAny(e, strings.Join(tones[1:], "")) {
			plain[strings.ReplaceAll(strings.ReplaceAll(e, tones[0], ""), variant, "")] = e
		}
	}

	var out bytes.Buffer
	in := ""
	for _, f := range faces {
		if f.group != in {
			in = f.group
			out.WriteString("=" + in + "\n")
		}
		if strings.ContainsAny(f.text+f.name, "~^\t;") {
			return nil, fmt.Errorf("%s %s can't be told from its marks", f.text, f.name)
		}
		key := strings.ReplaceAll(f.text, variant, "")
		e := f.text
		if t, ok := plain[key]; ok {
			var err error
			if e, err = markTones(f.text, t, toned); err != nil {
				return nil, err
			}
			delete(plain, key)
		}
		out.WriteString(e + "\t" + f.name)
		if more := others(f.name, words[key]); more != "" {
			out.WriteString(";" + more)
		}
		out.WriteString("\n")
	}
	if len(plain) > 0 {
		return nil, fmt.Errorf("no emoji for those in a skin tone: %q", plain)
	}
	return out.Bytes(), nil
}

// markTones returns text with marks where the skin tone goes. first is the emoji in the
// first tone.
func markTones(text, first string, toned map[string]bool) (string, error) {
	var b strings.Builder
	rest := text
	for _, r := range first {
		c := string(r)
		switch {
		case c != tones[0]:
			var ok bool
			if rest, ok = strings.CutPrefix(rest, c); !ok {
				return "", fmt.Errorf("%s isn't %s with a skin tone", first, text)
			}
			b.WriteString(c)
		case strings.HasPrefix(rest, variant):
			rest = rest[len(variant):]
			b.WriteByte('^')
		default:
			b.WriteByte('~')
		}
	}
	marked := b.String()
	if rest != "" || strings.NewReplacer("~", "", "^", variant).Replace(marked) != text {
		return "", fmt.Errorf("%s isn't %s with a skin tone", first, text)
	}
	for _, t := range tones {
		if e := strings.NewReplacer("~", t, "^", t).Replace(marked); !toned[e] {
			return "", fmt.Errorf("%s doesn't come in every skin tone", text)
		}
	}
	return marked, nil
}

// others returns the words of phrases that aren't in name.
func others(name string, phrases []string) string {
	split := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune(" ;|:,()“”", r) })
	}
	has := split(name)
	var out []string
	for _, p := range phrases {
		for _, w := range split(p) {
			if !slices.Contains(has, w) {
				has, out = append(has, w), append(out, w)
			}
		}
	}
	return strings.Join(out, " ")
}
