// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback_test

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"github.com/charmbracelet/x/ansi"
)

// A footer of hints. Each one is marked with whether its action can run.
func ExampleStyles_Hint() {
	st := feedback.DefaultStyles(style.Default().On(style.Surface))
	edit := key.New("app.edit", "edit", "e")
	del := key.New("app.delete", "delete", "d")
	seal := key.New("app.seal", "seal", "S")

	footer := bloom.Row(
		st.Hint(edit, feedback.Unknown, ""),
		st.Hint(del, feedback.Denied, "needs delete on secret/"),
		st.Hint(seal, feedback.Pending, "runs once two operators approve"),
	).Gap(2)

	fmt.Println(trim(bloom.Render(40, 1, footer)))
	// Output:
	// e? edit  ⊘ d delete  ⧗ S seal
}

// The items of a menu, marked in the same way as the keys in a footer. An
// item that can't run is dimmed, and its tooltip says why.
func ExampleStyles_Item() {
	st := feedback.DefaultStyles(style.Default().On(style.Overlay))
	menu := bloom.Column(
		bloom.Fixed(1, st.Item("Open", feedback.Allowed, "")),
		bloom.Fixed(1, st.Item("Rename", feedback.ReadOnly, "")),
		bloom.Fixed(1, st.Item("Delete", feedback.Unavailable, "the mount is sealed")),
	)

	fmt.Println(trim(bloom.Render(12, 3, menu)))
	// Output:
	// Open
	// ◇ Rename
	// ∅ Delete
}

// A button that's dimmed because of its status. The status's mark goes
// before the label in the button's own style, so the mark keeps the
// button's fill.
func ExampleStyles_State() {
	sc := style.Default().On(style.Raised)
	st := feedback.DefaultStyles(sc)
	status := feedback.Denied

	button := sc.Tone(style.Danger, style.Solid, st.State(status)).Padding(0, 1)
	node := bloom.Text(st.Mark(status).Prefix + "Delete").Style(button).Tooltip(feedback.Tip(status, ""))

	fmt.Println(trim(bloom.Render(12, 1, bloom.Row(bloom.Auto(node)))))
	// Output:
	//  ⊘ Delete
}

// Spinners that have finished, each with a mark of how it went.
func ExampleSpinner_Finish() {
	sc := style.Default().Scope
	steps := []struct {
		label string
		o     feedback.Outcome
	}{
		{"Built bloom", feedback.Succeeded},
		{"Linted, with 2 warnings", feedback.Warned},
		{"Tests failed", feedback.Failed},
		{"Deploy canceled", feedback.Canceled},
	}
	rows := make([]bloom.Child, 0, len(steps))
	for _, step := range steps {
		s := feedback.NewSpinner(step.label).Styles(feedback.DefaultSpinnerStyles(sc))
		s.Start()
		rows = append(rows, s.Finish(step.o))
	}

	fmt.Println(trim(bloom.Render(30, len(rows), bloom.Column(rows...))))
	// Output:
	// ✓ Built bloom
	// ! Linted, with 2 warnings
	// ✗ Tests failed
	// – Deploy canceled
}

// The frames of a spin without styles, so that a button, for example, can
// draw them in its own style.
func ExampleSpin_Text() {
	for _, sp := range []feedback.Spin{feedback.QuadGap, feedback.Meter, feedback.Scanner(5)} {
		frames := make([]string, 0, 4)
		for i := range 4 {
			frames = append(frames, sp.Text(i))
		}
		fmt.Println(strings.Join(frames, " "))
	}
	// Output:
	// ⠴ ⠦ ⠖ ⠲
	// ▱▱▱ ▰▱▱ ▰▰▱ ▰▰▰
	// ●···· •●··· ••●·· •••●·
}

// A custom spin: a half circle that turns.
func ExampleNewSpin() {
	sp := feedback.NewSpin(100*time.Millisecond, "◐", "◓", "◑", "◒")
	fmt.Println(sp.Len(), sp.Width(), sp.Period(), sp.Text(sp.Index(250*time.Millisecond)))
	// Output:
	// 4 1 400ms ◑
}

// Two spinners given the same metronome share its beats, at most 10 a
// second, apart from the rest of the program's. The first to start asks for
// the next beat. The second finds it already on its way, so it has no
// command to return.
func ExampleMetronome() {
	beat := feedback.NewMetronome().FPS(10)
	a := feedback.NewSpinner("Fetching").Metronome(beat)
	b := feedback.NewSpinner("Compiling").Metronome(beat)
	fmt.Println(a.Start() != nil, b.Start() != nil)
	// Output:
	// true false
}

// A spin that shows random bits.
func ExampleScrambleOf() {
	sp := feedback.ScrambleOf(8, "01")
	fmt.Println(sp.Width(), strings.Trim(sp.Text(0), "01") == "")
	// Output:
	// 8 true
}

// trim removes the styles from s, and the spaces at the end of each line.
func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

// A progress bar with a label before it and the percent after it. Its value
// is a fraction, and the end of its fill moves in eighths of a cell.
func ExampleProgress() {
	p := feedback.NewProgress().Set(0.62)
	row := bloom.Row(bloom.Auto(bloom.Text("Indexing")), bloom.Fill(p)).Gap(1)

	fmt.Println(trim(bloom.Render(32, 1, row)))
	// Output:
	// Indexing ███████████▏░░░░░░  62%
}

// A download that shows how many bytes are done of the total.
func ExampleProgress_Total() {
	p := feedback.NewProgress().Total(48e6).Unit(feedback.Bytes).Readouts(feedback.Count)
	p.Set(18.2e6)

	fmt.Println(trim(bloom.Render(36, 1, p)))
	// Output:
	// █████████░░░░░░░░░░░░░░░ 18 MB/48 MB
}

// The package's bars: blocks, a thin line, and segments. The segmented bar
// has one segment for each step, because its total is a whole number.
func ExampleBar() {
	sc := style.Default().Scope
	for _, bar := range []feedback.Bar{feedback.BlockBar, feedback.LineBar, feedback.SegmentBar} {
		p := feedback.NewProgress().Styles(feedback.ProgressStylesFor(sc, bar)).
			Total(8).Set(5).Readouts(feedback.Count)
		fmt.Println(trim(bloom.Render(24, 1, p)))
	}
	// Output:
	// ████████████▌░░░░░░░ 5/8
	// ━━━━━━━━━━━━╾─────── 5/8
	// ■ ■ ■ ■ ■ □ □ □ 5/8
}

// Amounts formatted as a count and in bytes.
func ExampleBytes() {
	fmt.Println(feedback.Number(7), feedback.Number(12_345), feedback.Bytes(512), feedback.Bytes(18.2e6))
	// Output:
	// 7 12k 512 B 18 MB
}

// Steps run one after another, with the program reporting how each went. The
// first that fails stops the checklist, which skips the remaining steps and
// shows why the step failed under it.
func ExampleChecklist() {
	c := feedback.NewChecklist(
		feedback.Step{Label: "Lint"},
		feedback.Step{Label: "Compile"},
		feedback.Step{Label: "Test"},
		feedback.Step{Label: "Publish"},
	).Title("Release")

	// As each step finishes, the next one starts. A real program also
	// returns the command from Start, along with one that runs the step.
	k, _ := c.Next()
	c.Start(k)
	c.Done(k)
	k, _ = c.Next()
	c.Start(k)
	c.Fail(k, errors.New("layer.go:88: undefined: Anchor"))
	_, more := c.Next()

	fmt.Println(trim(bloom.Render(40, 6, c)))
	fmt.Println(c.Status(), more)
	// Output:
	// Release                           failed
	// ✓ Lint                              0.0s
	// ✗ Compile                           0.0s
	//   │ layer.go:88: undefined: Anchor
	// ⊘ Test
	// ⊘ Publish
	// failed false
}

// More about each step on its own row: how a step went, how far one is, and what
// another waits for.
func ExampleChecklist_Summary() {
	c := feedback.NewChecklist(
		feedback.Step{Label: "Checkout"},
		feedback.Step{Label: "Install"},
		feedback.Step{Label: "Publish"},
	)
	// Without motion, the spinner is still.
	st := feedback.DefaultChecklistStyles(style.Default().Scope)
	st.Spinner.Motion = anim.Off
	c.Styles(st)

	bar := feedback.NewProgress().Set(0.5)
	c.Summary(func(s feedback.StepInfo) bloom.Child {
		switch {
		case s.Key == "Checkout" && s.State == feedback.StepDone:
			return bloom.Text("0e62bb8").Truncate()
		case s.Key == "Install" && s.State == feedback.StepRunning:
			return bar
		case s.Key == "Publish" && s.State == feedback.StepPending:
			return bloom.Row(bloom.Space(), bloom.Text("needs approval").Truncate())
		}
		return nil
	})
	c.Start("Checkout")
	c.Done("Checkout")
	c.Start("Install")

	fmt.Println(trim(bloom.Render(40, 3, c)))
	// Output:
	// ✓ Checkout 0e62bb8                  0.0s
	// … Install ███████████░░░░░░░░░░░  50% 0s
	// ○ Publish                 needs approval
}

// Sub-steps joined to their step as a tree. The step is done once its
// sub-steps have all finished. A step that's done hides its sub-steps until
// it's expanded, for example by a click on it.
func ExampleChecklistStylesFor() {
	c := feedback.NewChecklist(
		feedback.Step{Label: "Run tests", Steps: []feedback.Step{
			{Label: "bloom/layer"}, {Label: "bloom/focus"}, {Label: "bloom/fx"},
		}},
		feedback.Step{Label: "Publish"},
	).Styles(feedback.ChecklistStylesFor(style.Default().Scope, feedback.ChecklistTree))
	c.Start("bloom/layer")
	c.Done("bloom/layer")
	c.Skip("bloom/focus")
	c.Done("bloom/fx")
	c.Expand("Run tests", true)

	fmt.Println(trim(bloom.Render(30, 5, c)))
	fmt.Println(c.State("Run tests"), c.Status())
	// Output:
	// ✓ Run tests               0.0s
	// ├ ✓ bloom/layer           0.0s
	// ├ ⊘ bloom/focus
	// └ ✓ bloom/fx              0.0s
	// ○ Publish
	// done running
}

// Downloads that run at once. One is done, one failed, and one goes on. The last
// row adds them up.
func ExampleTasks() {
	t := feedback.NewTasks(
		feedback.Task{Name: "base", Note: "alpine:3.20", Total: 3.4e6},
		feedback.Task{Name: "build", Note: "linux/amd64", Total: 44.6e6},
		feedback.Task{Name: "docs", Total: 2e6},
	).Unit(feedback.Bytes).Columns(feedback.ColumnBar, feedback.ColumnPercent, feedback.ColumnSize)

	// A real program returns the commands from these, which move the bars. It
	// also passes every message to Update.
	t.Styles(still(feedback.TasksBlock))
	t.Start("base")
	t.Done("base")
	t.To("build", 32.1e6)
	t.Fail("docs", errors.New("404 not found"))

	fmt.Println(trim(bloom.Render(60, 5, t)))
	fmt.Println(t.Status(), t.Count(feedback.TaskFailed))
	// Output:
	// ✓ base  alpine:3.20  3.4 MB  in 0.0s
	// … build  linux/amd64 ███████████████▊░░░░░░  71% 32 MB/45 MB
	// ✗ docs               404 not found
	// ────────────────────────────────────────────────────────────
	// Σ total              ███████████████▌░░░░░░  71% 36 MB/50 MB
	// running 1
}

// still returns the styles of look without motion, for output that's always the
// same.
func still(look feedback.TasksLook) feedback.TasksStyles {
	st := feedback.TasksStylesFor(style.Default().Scope, look)
	st.Spinner.Motion, st.Bar.Motion, st.OverallBar.Motion = anim.Off, anim.Off, anim.Off
	return st
}

// A column of the program's own, beside the percent.
func ExampleTaskColumn() {
	peers := map[string]int{"debian.iso": 48, "arch.iso": 7}
	t := feedback.NewTasks(
		feedback.Task{Name: "debian.iso", Total: 100},
		feedback.Task{Name: "arch.iso", Total: 100},
	).Header("FILE").OverallLabel("").Columns(feedback.ColumnPercent, feedback.TaskColumn{
		Title: "PEERS",
		Text:  func(t feedback.TaskInfo) string { return strconv.Itoa(peers[t.Key]) },
	}).Styles(still(feedback.TasksCompact))
	t.To("debian.iso", 62)
	t.To("arch.iso", 9)

	fmt.Println(trim(bloom.Render(40, 3, t)))
	// Output:
	//   FILE       DONE PEERS
	// … debian.iso  62% 48
	// … arch.iso     9% 7
}

// Counts, up to a limit. A tooltip has the whole number.
func ExampleNewCount() {
	row := bloom.Row(
		bloom.Text("Inbox"), feedback.NewCount(3),
		bloom.Text("Alerts"), feedback.NewCount(128).Tone(style.Danger),
	).Gap(1)

	fmt.Println(trim(bloom.Render(40, 1, row)))
	// Output:
	// Inbox [3] Alerts [99+]
}

// A badge in each of its looks. The default theme has only the terminal's 16
// colors, so the soft one is in brackets, as an outline is.
func ExampleBadge_Variant() {
	for _, v := range style.Variants() {
		b := feedback.NewBadge("passing").Tone(style.Success).Variant(v)
		fmt.Printf("%-8s%s\n", v, trim(bloom.Render(12, 1, b)))
	}
	// Output:
	// solid    passing
	// soft    [passing]
	// outline [passing]
	// ghost   passing
	// link    passing
}

// What's up, in the tones of dots and in words.
func ExampleDot() {
	services := bloom.Column(
		feedback.NewDot("api").Note("live").Tone(style.Success),
		feedback.NewDot("worker").Note("degraded").Tone(style.Warning),
	)

	fmt.Println(trim(bloom.Render(20, 2, services)))
	// Output:
	// ● api live
	// ● worker degraded
}

// People by their initials, and whether they're around.
func ExampleAvatar() {
	people := bloom.Row(
		feedback.NewAvatar("Lena Sommer").Presence(feedback.Online),
		feedback.NewAvatar("Mika Kaur").Presence(feedback.Away),
		feedback.NewAvatar("deploy-bot").Presence(feedback.Offline),
	).Gap(1)

	fmt.Println(trim(bloom.Render(24, 1, people)))
	// Output:
	//  LS  ●  MK  ◐  DB  ○
}

// A tag that sends a message when it's removed.
func ExampleTag() {
	t := feedback.NewTag("backend")
	fmt.Println(trim(bloom.Render(20, 1, t)))
	fmt.Println("remove", t.Remove()().(feedback.RemoveMsg).Text)
	// Output:
	// [backend ×]
	// remove backend
}
