// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package feedback holds petals that show the state of work and of actions.
// They are:
//
//   - [Spinner] shows that something is working.
//   - [Progress] shows how much of something is done.
//   - [Checklist] shows a list of steps as they run.
//   - [Tasks] shows many tasks that run at once, with a bar for each and for
//     all of them.
//   - [Status] marks whether an action can run.
//   - [Badge], [Tag], [Dot] and [Avatar] are small labels, for counts,
//     filters, the state of a service, and people.
//
// For how full something is, such as a disk, see
// [bloomfx.dev/petals/feedback/gauge]. For a stopwatch or a countdown, see
// [bloomfx.dev/petals/feedback/timer].
//
// # Spinners
//
// A [Spinner] is a small animated glyph with an optional label and the time
// spent. When the work ends, a mark of how it went replaces the glyph:
//
//	⠴ Building bloom 12s
//	✓ Built bloom 14s
//
//	m.build = feedback.NewSpinner("Building bloom").ShowElapsed(0).Delay(150 * time.Millisecond)
//	return m.build.Start() // in Init, or once the work starts
//
//	// in Update, for every message:
//	if cmd, ok := m.build.Update(msg); ok {
//		return m, cmd
//	}
//	// once the work is done:
//	m.build.Finish(feedback.Succeeded)
//
// The frames of a spinner's animation are a [Spin]. The package has these:
//
//   - One cell wide: [QuadGap], which is the default, [QuadPair], [QuadDot],
//     [QuadFill], [Dots], [Snake], [FullGap], [Line], [Arc], [Bounce],
//     [Pulse], [Clock] and [Grow].
//   - Several cells wide: [Meter], [Points], [Ring] and [Orbit].
//   - Any width: [Scanner], [Wave], [Scramble] and [ScrambleOf].
//
// [Scanner] is a light that sweeps along a track with a fading trail. [Wave]
// is a row of bars that rise and fall like a level meter. [Scramble] is
// braille that changes at random, and [ScrambleOf] does the same with your
// own glyphs. [NewSpin] makes a spin from your own frames.
//
// Each cell of a frame is lit from 0 to 1, which lets a trail fade or a
// pulse swell. Where colors can't be mixed, the light changes in steps of
// bold, plain and dim.
//
// These options change how a spinner looks and moves:
//
//   - [Spinner.Spin] sets the spin.
//   - [Spinner.Tone] colors the spin in one tone, or with a gradient of
//     several that flows across it.
//   - [Spinner.Shimmer] sweeps a band of light across the label.
//   - [Spinner.Ellipsis] adds dots after the label that count up.
//   - [Spinner.Reverse] runs the spin, the gradient's flow and the
//     shimmer backwards.
//   - [Spinner.SlowAfter] draws the time in the warning tone once the work
//     is slow.
//   - [Spinner.Delay] keeps the spinner hidden at first, so it doesn't show
//     for work that's done quickly.
//   - [Spinner.Entrance] fills the spinner in one cell and one character at
//     a time, in random order.
//
// For anything else, give [Spinner.Styles] or [Spinner.StylesFunc] a
// [SpinnerStyles], starting from [SpinnerStylesFor] a spin and its tones.
//
// A spinner is drawn again only when what it draws changes, for example with
// each frame of its spin. While it isn't laid out, for example in a hidden
// tab, it isn't drawn again until it shows.
//
// The spinners in a program share their beats, because each is passed the
// others' messages. A page of them, such as one for each step of a build,
// is therefore drawn together, at most 20 times a second, rather than once
// for each. To draw some of them at a different rate from the rest, give
// them a [Metronome]:
//
//	slow := feedback.NewMetronome().FPS(10)
//	s := feedback.NewSpinner("Indexing").Metronome(slow)
//
// With motion reduced, a spin one cell wide still turns, because it stays in
// place. A wider one, such as [Scanner] or [Wave], is replaced by a "…" that
// fades in and out, if colors can be mixed. With motion off, every spin is
// replaced by a still "…". The time spent counts up either way.
//
// # Progress bars
//
// A [Progress] bar shows how much of something is done. Readouts after it
// can show the percent, the count, the rate, and the time spent and left
// (see [Readout]):
//
//	Downloading ████████▋░░░░░  62% 18 MB/s eta 7s
//
//	m.dl = feedback.NewProgress().Total(size).
//		Unit(feedback.Bytes).Readouts(feedback.Percent | feedback.Rate | feedback.ETA)
//	return m.dl.Start() // in Init, or once the work starts
//
//	// as the work moves on:
//	return m, m.dl.Add(float64(n))
//
//	// in Update, for every message:
//	if cmd, ok := m.dl.Update(msg); ok {
//		return m, cmd
//	}
//
// It has no label of its own. Put one beside it, so you can style it,
// truncate it, or line it up in a column with others:
//
//	bloom.Row(bloom.Fixed(12, bloom.Text("Downloading").Truncate()), bloom.Fill(m.dl)).Gap(1)
//
// Its values are fractions from 0 to 1, until [Progress.Total] sets how much
// there is to do. [Progress.To] and [Progress.Add] spring the fill to the
// new value, and [Progress.Set] jumps there. The end of the fill moves in
// eighths of a cell. The rate is a moving average of the last few seconds,
// and fades once the work stalls. The time left is computed from the rate.
//
// These options change how a bar looks:
//
//   - [Progress.Bar] sets its glyphs: [BlockBar], the thin [LineBar], or
//     [SegmentBar], which has a segment for each step.
//   - [Progress.Tone] colors the fill in one tone, or with a gradient of
//     several that spans the fill.
//   - [Progress.Across] makes that gradient span the whole bar instead, so
//     more of it shows as the bar fills.
//   - [Progress.Thresholds] colors the bar and its percent by how much is
//     done. For example, a disk can turn to the warning tone once it's
//     70% full, or a battery once it's down to 30%.
//   - [Progress.Inside] draws the percent over the middle of the bar.
//
// For anything else, give [Progress.Styles] or [Progress.StylesFunc] a
// [ProgressStyles], starting from [ProgressStylesFor] a bar and its tones.
// Its [ProgressStyles.Color] is a [ColorFunc], which colors each cell by how
// much is done and where the cell is.
//
// Where colors can be mixed, a block bar draws a gradient with two colors in
// each cell, so it's smooth. Its track is a fill of the track's color (see
// [ProgressStyles.TrackFill]). With 16 colors or none, the bar uses one
// color for each cell, and the track is drawn with its glyph.
//
// While its total isn't known, a band of light sweeps across the bar to show
// that it's working. If the total is known, [Progress.Glint] can pass a band
// of light over the fill until everything is done.
//
// Bars share beats with the spinners in the program, on a [Metronome]. They
// ask for beats only while something they draw moves with time: a sweep, a
// glint, a time or a rate.
//
// With motion reduced or off, the fill jumps to each value, there's no
// glint, and the sweep stands still in the middle. With motion reduced, the
// sweep also fades in and out.
//
// # Checklists
//
// A [Checklist] shows a list of steps as they run. Each step shows its
// state, how long it took, and what it printed. Steps can have sub-steps,
// and the state of a step with sub-steps comes from theirs. The first step
// that fails stops the checklist: the steps that haven't started are
// skipped, and finished steps stay as they are.
//
//	╭─ CI ──────────────────── running ─╮
//	│ ✓ Checkout                   0.6s │
//	│ ⠴ Run tests                   14s │
//	│   ✓ bloom/layer              3.1s │
//	│   ⠴ bloom/focus               11s │
//	│     │ === RUN TestFocusRing/wraps │
//	│ ○ Publish                         │
//	╰───────────────────────────────────╯
//
//	m.ci = feedback.NewChecklist(
//		feedback.Step{Key: "checkout", Label: "Checkout"},
//		feedback.Step{Key: "test", Label: "Run tests", Steps: tests},
//		feedback.Step{Key: "publish", Label: "Publish"},
//	).Title("CI").FocusFrom(&m.focus)
//
//	// as each step starts, and goes:
//	return m, m.ci.Start("checkout")
//	m.ci.Print("checkout", line)
//	m.ci.Done("checkout") // or Warn("checkout", warning), Fail("checkout", err), or Skip
//
//	// in Update, for every message:
//	if cmd, ok := m.ci.Update(msg); ok {
//		return m, cmd
//	}
//
// The program runs the steps and reports how each one goes. To run them one
// after another until one fails, use [Checklist.Next], which returns the
// next step to run. A step can also finish with a warning, !, which doesn't
// stop the checklist.
//
// A step's [Step.Body] is another petal that's drawn under it while it runs,
// such as [Tasks] for what the step does at once. It's hidden once the step is
// done, and a click on the step shows it again:
//
//	feedback.Step{Key: "pull", Label: "Pull layers", Body: m.layers}
//
// A running step shows the last line it printed. A step that warned shows
// its warning. A failed step shows its last lines and why it failed. A click
// on a step shows or hides everything it printed, in a viewport that starts
// at the end and follows new output. A click on a step with sub-steps shows
// or hides them. They're hidden once the step is done.
//
// Everything a step prints is kept in a [bloom.Buffer], which
// [Checklist.Output] returns. The buffer is an [io.Writer], so in Update you
// can write a command's output to it as it arrives. It accepts a line in
// parts, and starts a line over at a carriage return, as a terminal does for
// a progress meter.
//
// The program can also show the buffer elsewhere, for example in a viewport
// of its own. [Checklist.Detail] replaces the viewport under a step with
// something else, for example a log viewer with a search.
//
// [Checklist.Summary] shows something on a step's own row, between its label and
// its time. For example, it can be a progress bar, what the step is waiting for,
// or how it went. It's the first to go where there's little room:
//
//	✓ Checkout  0e62bb8                0.6s
//	⠴ Install   ██████████▋░░░░░  64%    4s
//	○ Publish   waiting for approval
//
//	m.ci.Summary(func(s feedback.StepInfo) bloom.Child {
//		if s.Key == "install" && s.State == feedback.StepRunning {
//			return m.bar // a Progress
//		}
//		return nil
//	})
//
// Keys bound in these, or in a step's body, work while the checklist has focus
// and its cursor is on the step. So every step can bind the same one, for example
// to cancel it.
//
// [Checklist.Look] sets the layout, a [ChecklistLook]:
//
//   - [ChecklistPlain] indents sub-steps under their step.
//   - [ChecklistTree] joins sub-steps to their step with lines.
//   - [ChecklistBoxed] draws a box with the title and the state of the
//     whole checklist on its border. It also shows more of what a running
//     step prints.
//
// Running steps are marked with spinners. They turn together, and share
// their beats with the program's other spinners.
//
// # Tasks
//
// [Tasks] show many things that run at once, such as downloads, one to a row.
// Each has a spinner, a bar, and columns that line up. The last row shows how all
// of them together are going:
//
//	╭─ Pulling 5 layers ── 1 done · 2 running · 1 waiting · 1 failed ─╮
//	│ ✓ base  alpine:3.20   3.4 MB  in 0.8s                           │
//	│ ⠴ build  linux/amd64  ██████████▊░░░  72% 11 MB/s   eta 3s      │
//	│ ⠴ assets  web/dist    ▋░░░░░░░░░░░░░   5% 1.1 MB/s  eta 16s     │
//	│ ✗ sha256:9c1f…e07     digest mismatch, expected 4be2…  r retry  │
//	│ ○ push                waiting                                   │
//	├─────────────────────────────────────────────────────────────────┤
//	│ Σ total               ███████▋░░░░░░  54% 12 MB/s   eta 9s      │
//	╰─────────────────────────────────────────────────────────────────╯
//
//	m.pull = feedback.NewTasks(
//		feedback.Task{Name: "base", Note: "alpine:3.20", Total: 3.4e6},
//		feedback.Task{Name: "build", Note: "linux/amd64", Total: 44.6e6},
//	).Title("Pulling 2 layers").Unit(feedback.Bytes).Boxed(true)
//
//	// as each task starts, moves on, and ends:
//	return m, m.pull.Start("build")
//	return m, m.pull.Add("build", float64(n))
//	return m, m.pull.Done("build") // or Fail("build", err)
//
//	// in Update, for every message:
//	if cmd, ok := m.pull.Update(msg); ok {
//		return m, cmd
//	}
//
// A task that's done is only a line with how much it was and how long it took.
// One that fails stays in its place, with why, and doesn't stop the others. With
// [Tasks.OnRetry], its row has a "retry" to click, and a key retries it while the
// tasks have focus.
//
// [Task.Total] is how much there is to do. While it isn't known, light sweeps
// across the task's bar, and across the last one. If no task has a total, the
// last row counts the tasks that are done. [Tasks.Overall] has its numbers.
// An empty [Tasks.OverallLabel] leaves the row out.
//
// [Tasks.Look] draws the bars with blocks or as thin lines, or leaves them out:
// see [TasksLook]. [Tasks.Columns] sets what's after each name, from
// [ColumnBar], [ColumnPercent], [ColumnRate], [ColumnETA], [ColumnSize],
// [ColumnElapsed] and any [TaskColumn] of the program's own. Where they don't
// fit, those at the end are dropped first.
//
// If there are more tasks than [Tasks.MaxRows], or than there's height for,
// those that failed or are running show first. A line counts the others, so the
// last row is always in sight.
//
// # Status
//
// [Status] says whether an action can run. It's marked in the same way
// wherever the action shows: in a footer, help, a menu, a button or a
// command palette. Users then learn the marks only once:
//
//	allowed      d delete
//	unknown      d? delete     not checked yet, so it can still be tried
//	denied     ⊘ d delete      not allowed
//	unavailable ∅ d delete     not possible here
//	read-only  ◇ d delete      the app's read-only mode blocks it
//	pending    ⧗ d delete      runs once something else, such as an approval
//
// Denied, unavailable and read-only actions are dimmed. The marks for
// read-only and pending are in the info tone, because neither is a problem
// with what the user may do. Every status except allowed has its own mark,
// so none depends on color alone.
//
//	st := feedback.DefaultStyles(theme.On(style.Surface))
//
//	footer := bloom.Row(
//		st.Hint(keys.Edit, feedback.Allowed, ""),
//		st.Hint(keys.Delete, feedback.Denied, "needs delete on secret/"),
//	).Gap(2)
//
// # Why it can't run
//
// Every marked hint and item has a tooltip that says why the action can't
// run, or may not. It's the app's own reason, or else what the status
// means (see [Tip]). An action that doesn't run (see [Status.Runs]) should
// still respond to its key and its click, by saying why rather than by
// doing nothing.
//
// # Where it shows
//
//   - In a footer or help, use [Styles.Hint] for a marked key and label.
//   - In a menu or palette, use [Styles.Item], or [Styles.Marked] for text
//     that you place yourself.
//   - On a button, put [Mark.Prefix] before the label, in the button's own
//     style. Pass [Styles.State] to [style.Scope.Tone], which dims the
//     button if its status is dimmed.
//
// # Styles
//
// [Styles] has a [Mark] for each status. A mark combines up to three things:
// a prefix before the action, a suffix after its key, such as the "?" of
// unknown, and dimming. [DefaultStyles] draws keys in bold, as in a footer.
// [StylesFor] draws them with the app's own [key.Kbd], such as keycaps.
//
// # Badges, tags, dots and avatars
//
// These are one line each, at their natural size, for putting beside other
// things:
//
//	badge     Alerts [99+]   [v2.14.0]   [failing]     (on a fill)
//	tag       [backend ×] [p1 ×]                       (on a fill)
//	dot       ● api live   ● worker degraded
//	avatar    [LS] ●  [MK] ◐  [JR] ⊖  [DB] ○           (on a fill)
//
//	feedback.NewBadge("failing").Tone(style.Danger)
//	feedback.NewCount(128).Tone(style.Danger).Variant(style.Solid)
//	feedback.NewDot("worker").Note("degraded").Tone(style.Warning)
//	feedback.NewAvatar("Liam Stanley").Presence(feedback.Online)
//
// Badges, tags and avatars each have a [style.Tone] and a [style.Variant]:
// solid, soft, or an outline, which is in brackets. A soft one is in brackets
// too where its fill can't show, as with 16 colors. Ghost and link leave only
// the text.
//
// A [NewCount] badge shows up to 99, or up to its [Badge.Max], and then "99+",
// with the whole number in its tooltip. [Capped] formats a count the same way,
// for text that goes elsewhere, such as on a tab.
//
// A [Dot] shows a status by its tone. Say it in words too, with [Dot.Note].
// Where there are no colors, info, warning and danger have shapes of their own.
// The dot pulses while it's live. All live dots pulse together, on the beats
// that spinners use:
//
//	return m.api.SetLive(true) // in Init, or once it's connected
//
//	// in Update, for every message:
//	cmd, _ := m.api.Update(msg)
//
// Where colors can be mixed, the pulse is a fade. Elsewhere the dot changes
// between ● and ○. A live dot that can't pulse, because motion is off, is a
// still ◉, or the shape of its tone.
//
// An [Avatar] has the [Initials] of a name, and a tone picked from the name, so
// that a person looks the same everywhere. Its tooltip has the name. The dot for
// each [Presence] has a shape of its own.
//
// A [Tag] is a badge that the user can remove, with a click on its "×", or with
// a key while it has focus. It then runs [Tag.OnRemove], or sends a [RemoveMsg]
// without it, and the program stops laying it out:
//
//	t := feedback.NewTag("backend").FocusFrom(&m.focus)
//	t.OnRemove(func() tea.Cmd { return m.removeFilter(t) })
//
// Keep tags and live dots in the model. Badges, avatars and other dots have no
// state, so they can be made in View.
//
// # Keys
//
// Of these petals, a [Checklist], [Tasks] and a [Tag] take keys, while they have
// focus (see [ChecklistKeyMap], [TasksKeyMap] and [TagKeyMap]):
//
//	checklist.up         ↑/k     the previous step
//	checklist.down       ↓/j     the next step
//	checklist.first      home    the first step
//	checklist.last       end     the last step
//	checklist.toggle     enter   show or hide the step's output or sub-steps (also space)
//	checklist.open       →/l     show them, or move to the first sub-step
//	checklist.close      ←/h     hide them, or move to the parent step
//	checklist.page-up    pgup    scroll an expanded step's output up a page
//	checklist.page-down  pgdown  scroll an expanded step's output down a page
//	tasks.retry          r       run the task that failed again
//	tasks.up             ↑/k     the previous task that failed
//	tasks.down           ↓/j     the next task that failed
//	tag.remove           backspace  ask to remove the tag (also delete)
//
// The other petals have no keymap.
package feedback
