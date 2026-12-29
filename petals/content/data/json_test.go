// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"reflect"
	"testing"
)

func TestParseJSON(t *testing.T) {
	t.Parallel()
	got, err := ParseJSON([]byte("\ufeff{\"b\": 1.50, \"a\": [true, null, \"x\\u00e9\\n\"], \"b\": {}}\n[]\n-0\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Node{
		{Kind: Object, Children: []Node{
			{Kind: Number, Key: "b", Value: "1.50"},
			{Kind: Array, Key: "a", Children: []Node{
				{Kind: Bool, Value: "true"}, {Kind: Null, Value: "null"}, {Kind: String, Value: "xé\n"},
			}},
			{Kind: Object, Key: "b"},
		}},
		{Kind: Array},
		{Kind: Number, Value: "-0"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	got, err = ParseJSON([]byte(" \n"))
	if err != nil || got != nil {
		t.Errorf("nothing gives %v, %v", got, err)
	}
}

func TestParseJSONErrors(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]string{
		"{\n  \"é\": x\n}": `line 2, column 8: invalid character 'x' at start of value`,
		`{"a": 1`:          `line 1, column 8: unexpected EOF`,
		`[1, 2`:            `line 1, column 6: unexpected EOF`,
		`{"a" 1}`:          `line 1, column 6: invalid character '1' after object name (expecting ':')`,
		`[1 2]`:            `line 1, column 4: invalid character '2' after array element (expecting ',' or ']')`,
	} {
		if _, err := ParseJSON([]byte(src)); err == nil || err.Error() != want {
			t.Errorf("%q\n got %v\nwant %s", src, err, want)
		}
	}
}

func TestMarshal(t *testing.T) {
	t.Parallel()
	n := Node{Kind: Object, Children: []Node{
		{Kind: Number, Key: "hex", Value: "0x1F"},
		{Kind: Number, Key: "mode", Value: "0644"},
		{Kind: Number, Key: "long", Value: "123456789012345678901234567890"},
		{Kind: Number, Key: "plus", Value: "+1_000.5"},
		{Kind: Number, Key: "inf", Value: "-.inf"},
		{Kind: Bool, Key: "yes", Value: "True"},
		{Kind: Null, Key: "none", Value: "~"},
		{Kind: Array, Key: "list", Children: []Node{{Kind: String, Value: "a\"b"}}},
	}}
	got, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"hex":31,"mode":420,"long":123456789012345678901234567890,"plus":1000.5,"inf":"-.inf","yes":true,"none":null,"list":["a\"b"]}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func FuzzParseJSON(f *testing.F) {
	f.Add([]byte(shop))
	f.Add([]byte("1 2 [3] \"\xff\" {\"a\":1,\"a\":2}"))
	f.Fuzz(func(t *testing.T, b []byte) {
		docs, err := ParseJSON(b)
		if err != nil {
			return
		}
		// What's copied is JSON that reads as the same nodes.
		for i := range docs {
			if docs[i].Kind != Object && docs[i].Kind != Array {
				continue
			}
			again, bad := ParseJSON([]byte(docs[i].text()))
			if bad != nil || len(again) != 1 || !same(&docs[i], &again[0]) {
				t.Errorf("%s copies as %s (%v)", b, docs[i].text(), bad)
			}
		}
		if len(b) < 1<<12 && jsontext.Value(b).IsValid() {
			m := New(docs...).ExpandTo(-1)
			render(m)
			render(m.Syntax(YAML))
		}
	})
}

// same reports whether a and b are written the same.
func same(a, b *Node) bool {
	if a.Kind != b.Kind || a.Key != b.Key || a.Value != b.Value || len(a.Children) != len(b.Children) {
		return false
	}
	for i := range a.Children {
		if !same(&a.Children[i], &b.Children[i]) {
			return false
		}
	}
	return true
}
