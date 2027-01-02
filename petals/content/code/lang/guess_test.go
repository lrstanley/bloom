// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lang

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The samples have a bit of everything in a few lines, which is hard. One can look like
// nothing, or like a language that it's close to.
func TestGuessSamples(t *testing.T) {
	near := map[*Language]*Language{SCSS: CSS, Scala: Kotlin}
	skip := map[*Language]bool{Markdown: true, YAML: true} // they have other languages in them
	known := map[*Language]bool{JSON: true}
	for _, c := range clues() {
		known[c.of] = true
	}
	files, err := filepath.Glob("testdata/samples/*")
	if err != nil || len(files) == 0 {
		t.Fatal("no samples", err)
	}
	found := 0
	for _, file := range files {
		text, readErr := os.ReadFile(file)
		if readErr != nil {
			t.Fatal(readErr)
		}
		switch want, got := For(file), Guess(string(text)); {
		case got == want:
			found++
		case got == Text, skip[want], got == near[want], !known[want] && near[want] == nil:
		default:
			t.Errorf("%s: %s, want %s", filepath.Base(file), got.Name, want.Name)
		}
	}
	if found < 25 {
		t.Errorf("found only %d of %d", found, len(files))
	}
}

func TestGuess(t *testing.T) {
	for _, tt := range []struct {
		text string
		want *Language
	}{
		{"", Text},
		{"hello world", Text},
		{"Some text: it has a colon.\nAnd another line, for good measure.", Text},
		{"src/\n  main.go\n  util.go\nREADME.md", Text},
		{"panic: runtime error: index out of range [3] with length 3\n\ngoroutine 1 [running]:\nmain.main()", Text},
		{"ERROR 2024-01-02 something failed\nINFO 2024-01-02 and then it didn't", Text},
		{"a = b + c", Text},
		{"npm install left-pad", Shell},
		{`{"items":[` + strings.Repeat(`{"id":1,"name":"one"},`, 400) + `{}]}`, JSON}, // in one long line
		{"{\n\"text\": \"" + strings.Repeat("x", 5000) + "\"\n}", JSON},
		{"\n" + `{"items":[` + strings.Repeat(`{"id":1,"name":"one"},`, 400) + `{}]}`, JSON},
		{"go test ./... -race", Shell},
		{"$ make build\nok", Shell},
		{"git checkout -b fix\ngit push -u origin fix", Shell},
		{"if err != nil {\n\treturn err\n}", Go},
		{"func main() {\n\tx := 1\n}", Go},
		{"const x = 1;\nconsole.log(x);", JavaScript},
		{"interface User {\n  name: string;\n  age?: number;\n}", TypeScript},
		{"export async function load(id: string): Promise<User> {\n  const r = await fetch(`/u/${id}`);\n  return r.json();\n}", TypeScript},
		{"def add(a, b):\n    return a + b", Python},
		{"for x in range(3):\n    print(x)", Python},
		{"fn main() {\n    let mut x = 1;\n    println!(\"{}\", x);\n}", Rust},
		{`{"name": "x", "list": [1, 2]}`, JSON},
		{"{\n  \"name\": \"x\",\n  \"list\": [", JSON},
		{"SELECT id, name\nFROM users\nWHERE age > 3", SQL},
		{"select * from users", SQL},
		{"name: ci\non: push\njobs:\n  test:\n    runs-on: ubuntu-latest", YAML},
		{"[package]\nname = \"x\"\nversion = \"0.1.0\"", TOML},
		{"@@ -1,3 +1,3 @@\n a\n-b\n+c", Diff},
		{"<div class=\"a\">\n  <p>hi</p>\n</div>", HTML},
		{".card {\n  color: red;\n  margin: 0 auto;\n}", CSS},
		{"FROM golang:1.24 AS build\nWORKDIR /src\nRUN go build ./...", Dockerfile},
		{"#include <stdio.h>\n\nint main(void) {\n  printf(\"hi\\n\");\n}", C},
		{"#include <iostream>\n\nint main() {\n  std::cout << \"hi\";\n}", CPP},
		{"public class Main {\n  public static void main(String[] args) {\n    System.out.println(\"hi\");\n  }\n}", Java},
	} {
		if got := Guess(tt.text); got != tt.want {
			t.Errorf("%q: %s, want %s", tt.text, got.Name, tt.want.Name)
		}
	}
}

func BenchmarkGuess(b *testing.B) {
	text, err := os.ReadFile("testdata/samples/main.go")
	if err != nil {
		files, _ := filepath.Glob("testdata/samples/*.go")
		text, _ = os.ReadFile(files[0])
	}
	b.SetBytes(int64(min(len(text), guessed)))
	for b.Loop() {
		Guess(string(text))
	}
}
