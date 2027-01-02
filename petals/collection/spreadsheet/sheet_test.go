// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestRef(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]Ref{
		"A1": {0, 0}, "b2": {1, 1}, "Z9": {25, 8}, "AA10": {26, 9}, "AZ1": {51, 0}, "ZZ1": {701, 0}, "AAA1": {702, 0},
		"XFD1048576": {maxCols - 1, maxRows - 1},
	} {
		got, err := ParseRef(name)
		if err != nil || got != want {
			t.Errorf("ParseRef(%q) = %v, %v, want %v", name, got, err, want)
		}
		if got.String() != strings.ToUpper(name) {
			t.Errorf("%q is written as %q", name, got)
		}
	}
	for _, name := range []string{"", "A", "1", "A0", "1A", "A1 ", "A1:B2", "XFE1", "A1048577", "A99999999999999999999", "AAAAAAAAAAAAAAAAAAAA1"} {
		if got, err := ParseRef(name); err == nil {
			t.Errorf("ParseRef(%q) = %v", name, got)
		}
	}
	for name, want := range map[string]string{"B3:D5": "B3:D5", "D5:B3": "B3:D5", "D3:B5": "B3:D5", "C4": "C4", "C4:C4": "C4"} {
		if got, err := ParseRange(name); err != nil || got.String() != want {
			t.Errorf("ParseRange(%q) = %v, %v, want %s", name, got, err, want)
		}
	}
	for _, name := range []string{"", ":", "A1:", ":A1", "A1:B2:C3", "A1-B2"} {
		if got, err := ParseRange(name); err == nil {
			t.Errorf("ParseRange(%q) = %v", name, got)
		}
	}
}

func TestRead(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]Value{
		"12": NumberOf(12), "-3.5": NumberOf(-3.5), "12,400": NumberOf(12400), "1e3": NumberOf(1000), "6000000000": NumberOf(6e9), ".5": NumberOf(0.5),
		"1,2": TextOf("1,2"), "12,40": TextOf("12,40"), "1_000": TextOf("1_000"), "0x10": TextOf("0x10"), "inf": TextOf("inf"), "NaN": TextOf("NaN"),
		"true": BoolOf(true), "FALSE": BoolOf(false), "'12": TextOf("12"), "'": TextOf(""), "'=A1": TextOf("=A1"),
		"hello": TextOf("hello"), "2026-01-02": TextOf("2026-01-02"), "": {}, "=": TextOf("="),
	} {
		if got := NewSheet().Set(Ref{}, text).Value(Ref{}); !reflect.DeepEqual(got, want) {
			t.Errorf("%q is %#v, want %#v", text, got, want)
		}
	}
}

func TestReadSpace(t *testing.T) {
	t.Parallel()
	if got := NewSheet().Set(Ref{}, " 7 ").Value(Ref{}); got != NumberOf(7) {
		t.Errorf("it's %v", got)
	}
}

func TestFormulas(t *testing.T) {
	t.Parallel()
	s := NewSheet(
		[]string{"1", "2", "3", "name", "TRUE"},
		[]string{"10", "", "30", "'5", "=1/0"},
		[]string{"-4", "0.5"},
	)
	for text, want := range map[string]string{
		"=1+2*3": "7", "=(1+2)*3": "9", "=2^3^2": "64", "=-2^2": "4", "=10/4": "2.5", "=1-2-3": "-4", "=8/4/2": "1",
		"= 1 +\t2 ": "3", "=50%": "0.5", "=200*10%": "20", "=--3": "3", "=+3": "3", "=1.5e2": "150", "=0.1+0.2": "0.3",
		"=A1+B1": "3", "=a1 + $B$1": "3", "=B2+1": "1", "=A1-A3": "5", "=-A2": "-10",
		"=SUM(A1:C1)": "6", "=sum(A1:C3)": "42.5", "=SUM(C3:A1)": "42.5", "=SUM(A1,B1,10)": "13", "=SUM(A1:A2,C1:C2)": "44", "=SUM()": "0",
		"=AVG(A1:C2)": "9.2", "=AVERAGE(1,2)": "1.5", "=AVG(B2:B2)": "#DIV/0!", "=COUNT(A1:D2)": "5", "=MIN(A1:C3)": "-4", "=MAX(A1:C3)": "30",
		"=MIN(B2:B2)": "0", "=MAX(B2:B2)": "0", "=MEDIAN(A1:C1)": "2", "=MEDIAN(1,2,3,10)": "2.5", "=MEDIAN(B2:B2)": "#NUM!",
		"=ABS(A3)": "4", "=INT(-1.5)": "-2", "=SQRT(16)": "4", "=SQRT(-1)": "#NUM!", "=MOD(-7,3)": "2", "=MOD(1,0)": "#DIV/0!",
		"=ROUND(2.5)": "3", "=ROUND(1.005,2)": "1.01", "=ROUND(-2.345,2)": "-2.35", "=ROUND(1234,-2)": "1200", "=ROUND(1,2,3)": "#VALUE!",
		"=1<2": "TRUE", "=2<=1": "FALSE", "=1=1": "TRUE", "=1<>1": "FALSE", `="a"="A"`: "TRUE", `="a"<"b"`: "TRUE", "=3>2": "TRUE", "=2>=3": "FALSE",
		`="a"&"b"&1`: "ab1", `="say ""hi"""`: `say "hi"`, "=D1&A1": "name1",
		"=IF(A1<B1,10,20)": "10", "=IF(A1>B1,10,20)": "20", "=IF(FALSE,1)": "FALSE", "=IF(TRUE,1,1/0)": "1", "=IF(1/0,1,2)": "#DIV/0!", "=IF()": "#VALUE!",
		"=AND(TRUE,A1<B1)": "TRUE", "=AND(TRUE,FALSE)": "FALSE", "=OR(FALSE,TRUE)": "TRUE", "=NOT(TRUE)": "FALSE", "=AND()": "#VALUE!",
		"=SPARK(A1:C1)": "▁▅█", "=SPARK(1,1)": "▅▅", "=SPARK(B2:B2)": "",
		"=1/0": "#DIV/0!", "=1e300*1e300": "#NUM!", "=D1+1": "#VALUE!", "=D2+1": "6", "=E1+1": "2", "=E2+1": "#DIV/0!", "=SUM(E1:E2)": "#DIV/0!",
		"=A1:B1": "#VALUE!", "=A1:B1+1": "#VALUE!", "=NOPE(1)": "#NAME?", "=nope": "#NAME?", "=XFE1": "#REF!",
		"=1+": "#ERROR!", "=*2": "#ERROR!", "=1 2": "#ERROR!", "=)": "#ERROR!", `="a`: "#ERROR!", "=SUM(1,)": "#ERROR!", "=A1:": "#ERROR!", "=1+?": "#ERROR!",
		"=SUM(A1:C1": "6", "=(1+2": "3",
	} {
		if got := s.Eval(At("H9"), text).String(); got != want {
			t.Errorf("%s is %s, want %s", text, got, want)
		}
	}
	if cols, rows := s.Size(); cols != 5 || rows != 3 {
		t.Errorf("trying formulas made the sheet %d by %d", cols, rows)
	}
}

// TestLongText has cells that each join the one before with itself.
func TestLongText(t *testing.T) {
	t.Parallel()
	s := NewSheet([]string{"abcdefghij"})
	for row := 1; row < 60; row++ {
		n := strconv.Itoa(row)
		s.Set(Ref{0, row}, "=A"+n+"&A"+n)
	}
	if got := s.Value(At("A12")); len(got.Text) != 10<<11 {
		t.Errorf("one is %d long", len(got.Text))
	}
	if got := s.Value(At("A60")); got.Err != errLong {
		t.Errorf("the last is %v", got)
	}
}

// TestReplace compares writing many cells at once with writing them one by one.
func TestReplace(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(3, 4))
	one, all := NewSheet(), NewSheet()
	for range 200 {
		var cs []change
		seen := map[Ref]bool{}
		for range r.IntN(20) {
			at := Ref{r.IntN(5), r.IntN(30)}
			if !seen[at] {
				seen[at] = true
				cs = append(cs, change{at: at, to: []string{"", "1", "=A1+1", "x"}[r.IntN(4)]})
			}
		}
		for _, c := range cs {
			one.Set(c.at, c.to)
		}
		all.replace(cs, func(c change) string { return c.to })
		if !reflect.DeepEqual(one.Rows(), all.Rows()) || len(one.cols) != len(all.cols) {
			t.Fatalf("it's\n%q\nwant\n%q", all.Rows(), one.Rows())
		}
	}
}

// TestPreviewCycle tries formulas that refer to their own cell, by way of others or not.
func TestPreviewCycle(t *testing.T) {
	t.Parallel()
	s := NewSheet([]string{"1", "=A1", "=SUM(B1:B2)", "=D2"})
	for text, want := range map[string]string{"=A1": "#CYCLE!", "=C1": "#CYCLE!", "=SUM(A1:D1)": "#CYCLE!", "=D1+2": "2", "=SUM(D1:D9)": "0"} {
		if got := s.Eval(At("A1"), text).String(); got != want {
			t.Errorf("%s is %s, want %s", text, got, want)
		}
	}
}

// TestSparse has a sheet of many columns that only have cells at both of their ends.
func TestSparse(t *testing.T) {
	t.Parallel()
	s := NewSheet()
	for col := range 2000 {
		s.Set(Ref{col, maxRows - 1}, "2").Set(Ref{col, 0}, "1")
	}
	if got := s.Stats(Range{To: Ref{maxCols - 1, maxRows - 1}}); got.Sum != 6000 || got.Numbers != 4000 {
		t.Errorf("it has %+v", got)
	}
	var got []string
	for at := range s.within(Range{At("C1"), Ref{3, maxRows - 1}}) {
		got = append(got, at.String())
	}
	if want := "[C1 D1 C1048576 D1048576]"; fmt.Sprint(got) != want {
		t.Errorf("it has %v, want %s", got, want)
	}
	s.Set(Ref{1999, maxRows - 1}, "").Set(Ref{1999, 0}, "").Set(Ref{5, 7}, "x").Set(Ref{5, 7}, "")
	if cols, rows := s.Size(); cols != 1999 || rows != maxRows || s.Text(Ref{5, 7}) != "" || s.Text(Ref{5, -1}) != "" {
		t.Errorf("it's %d by %d", cols, rows)
	}
}

// TestLongFormulas checks that no formula is too much for the parser.
func TestLongFormulas(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"=" + strings.Repeat("(", 1_000_000), "=" + strings.Repeat("-", 1_000_000) + "1", "=" + strings.Repeat("SUM(", 300_000),
		"=" + strings.Repeat("2^", 300_000) + "1", "=1" + strings.Repeat("+1", 300_000), "=1" + strings.Repeat("%", 300_000),
	} {
		if got := NewSheet().Set(Ref{}, text).Value(Ref{}); got.Kind != Failed {
			t.Errorf("%.10s… is %v", text, got)
		}
	}
	if got := NewSheet().Set(Ref{}, "=1"+strings.Repeat("+1", 1000)).Value(Ref{}); got.Number != 1001 {
		t.Errorf("a long sum is %v", got)
	}
}

func FuzzFormula(f *testing.F) {
	for _, s := range []string{"=SUM(A1:B2)*-2%", `="a""b"&$C$3`, "=IF(A1<>1,,2)", "=1e+", "=A1:$B", "'x", "=é(1)"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		s := NewSheet([]string{"1", "2"}, []string{"x", "=A1+1"})
		s.Set(At("C3"), text)
		_ = s.Value(At("C3")).String()
		_ = s.Value(At("B2")).String()
		for _, u := range uses(text) {
			if u.from < 0 || u.to > len(text) || u.from >= u.to {
				t.Errorf("%q uses %v", text, u)
			}
		}
		if got := moved(moved(text, 0, 0), 0, 0); got != moved(text, 0, 0) {
			t.Errorf("%q is %q", text, got)
		}
		_ = closed(text)
		for _, by := range []shift{{at: 1, n: 2}, {at: 0, n: -2}, {cols: true, at: 1, n: 1}, {cols: true, at: 2, n: -1}} {
			if got := by.text(text); got != text && (text == "" || text[0] != '=') {
				t.Errorf("%q is %q, and no formula", text, got)
			}
		}
	})
}

// TestRecalculate changes what formulas refer to.
func TestRecalculate(t *testing.T) {
	t.Parallel()
	s := NewSheet([]string{"1", "=A1*2", "=B1+1"}, []string{"=SUM(A1:C1)"})
	check := func(want string) {
		t.Helper()
		got := fmt.Sprint(s.Value(At("B1")), s.Value(At("C1")), s.Value(At("A2")))
		if got != want {
			t.Errorf("they're %s, want %s", got, want)
		}
	}
	check("2 3 6")
	s.Set(At("A1"), "10")
	check("20 21 51")
	s.Set(At("A1"), "")
	check("0 1 1")
	s.Set(At("A1"), "x")
	check("#VALUE! #VALUE! #VALUE!")
	s.Set(At("B1"), "4")
	check("4 5 9")
	if got := s.Eval(At("B1"), "=A2"); got.Err != errCycle {
		t.Errorf("trying a circle is %v", got)
	}
	check("4 5 9")
	n := 7.0
	s.Func("now", func([]Arg) Value { return NumberOf(n) }).Set(At("B1"), "=NOW()")
	check("7 8 15")
	n = 8
	check("7 8 15")
	s.Recalculate()
	check("8 9 17")
}

func TestCycles(t *testing.T) {
	t.Parallel()
	// A1, B1 and C1 are a circle, D1 refers to itself, E1 only to one of the circle, and G1 to none.
	s := NewSheet([]string{"=B1", "=C1+1", "=SUM(A1:A1)", "=D1", "=A1", "5", "=F1"})
	for _, first := range "ABCDEFG" {
		s.Recalculate()
		s.Value(At(string(first) + "1"))
		for col, want := range []string{"#CYCLE!", "#CYCLE!", "#CYCLE!", "#CYCLE!", "#CYCLE!", "5", "5"} {
			if got := s.Value(Ref{col, 0}).String(); got != want {
				t.Errorf("from %c, %v is %s, want %s", first, Ref{col, 0}, got, want)
			}
		}
	}
	s.Set(At("C1"), "1")
	if got := s.Value(At("E1")).String(); got != "2" {
		t.Errorf("without the circle it's %s", got)
	}
}

// TestDeep has a formula in each row that refers to the one above.
func TestDeep(t *testing.T) {
	t.Parallel()
	const n = 200_000
	s := NewSheet([]string{"1"})
	for row := 1; row < n; row++ {
		s.Set(Ref{0, row}, "=A"+strconv.Itoa(row)+"+1")
	}
	if got := s.Value(Ref{0, n - 1}).Number; got != n {
		t.Errorf("the last is %v, want %d", got, n)
	}
}

func TestStats(t *testing.T) {
	t.Parallel()
	s := NewSheet([]string{"1", "x", "=A1*4"}, []string{"-2", "", "=1/0"})
	r, _ := ParseRange("A1:C2")
	if got, want := s.Stats(r), (Stats{Cells: 6, Numbers: 3, Sum: 3, Min: -2, Max: 4}); got != want || got.Avg() != 1 {
		t.Errorf("they're %+v, want %+v", got, want)
	}
	if got := s.Stats(Range{At("X1"), At("Z9")}); got != (Stats{Cells: 27}) || got.Avg() != 0 {
		t.Errorf("nothing has %+v", got)
	}
}

func TestRows(t *testing.T) {
	t.Parallel()
	rows := [][]string{{"a", "=B2", ""}, {"", "2", "'3"}}
	if got := NewSheet(rows...).Rows(); !reflect.DeepEqual(got, rows) {
		t.Errorf("they're %q", got)
	}
	s := NewSheet(rows...).Set(At("B2"), "").Set(At("C2"), "").Set(Ref{maxCols, 0}, "1").Set(Ref{-1, 0}, "1")
	if cols, rows := s.Size(); cols != 2 || rows != 1 {
		t.Errorf("it's %d by %d", cols, rows)
	}
}

func TestDecimals(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		n      float64
		places int
		sep    string
		want   string
	}{
		{1234567.891, 2, ",", "1,234,567.89"},
		{-1234.5, 0, ",", "-1,235"},
		{6e9, -1, ",", "6,000,000,000"},
		{999, -1, ",", "999"},
		{-999, -1, ",", "-999"},
		{1234.5, -1, "", "1234.5"},
		{0.1 + 0.2, -1, ",", "0.3"},
		{-0.001, 2, ",", "0.00"},
		{1e21, -1, ",", "1e+21"},
		{math.Copysign(0, -1), -1, "", "0"},
	} {
		if got := Decimals(tt.places, tt.sep)(Ref{}, tt.n); got != tt.want {
			t.Errorf("%v with %d places is %q, want %q", tt.n, tt.places, got, tt.want)
		}
	}
}

func TestMoved(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		text       string
		cols, rows int
		want       string
	}{
		{"=A1+B$2*$C3-$D$4", 1, 2, "=B3+C$2*$C5-$D$4"},
		{"=SUM(A1:B2)", 0, 1, "=SUM(A2:B3)"},
		{"=A1", -1, 0, "=#REF!"},
		{`="A1"&A1`, 0, 1, `="A1"&A2`},
		{"A1", 1, 1, "A1"},
		{"=LOG10(A1) + 2", 1, 0, "=LOG10(B1) + 2"},
	} {
		if got := moved(tt.text, tt.cols, tt.rows); got != tt.want {
			t.Errorf("%s is %s, want %s", tt.text, got, tt.want)
		}
	}
	for text, want := range map[string]string{"=SUM(A1": "=SUM(A1)", "=((1)": "=((1))", `="("`: `="("`, "(": "(", "=1": "=1"} {
		if got := closed(text); got != want {
			t.Errorf("%s is closed as %s, want %s", text, got, want)
		}
	}
}

func TestSplit(t *testing.T) {
	t.Parallel()
	for text, want := range map[string][][]string{
		"a": {{"a"}}, "a\tb\nc\td\n": {{"a", "b"}, {"c", "d"}}, "a\n\nb": {{"a"}, {""}, {"b"}},
		"\t": {{"", ""}}, "\"a\tb\"\tc": {{"a\tb", "c"}}, `"a" b`: {{`"a" b`}}, `"say ""hi"""`: {{`say "hi"`}}, "\"a\nb\"\nc": {{"a\nb"}, {"c"}}, `"`: {{`"`}},
	} {
		var got [][]string
		for _, row := range split(text) {
			var texts []string
			for _, c := range row {
				texts = append(texts, c.text)
			}
			got = append(got, texts)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q is %q, want %q", text, got, want)
		}
	}
}
