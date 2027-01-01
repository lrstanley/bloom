---
title: not shown
---
# Bloom guide

A **layout** library for *terminal* programs, with ~~strings~~ nodes. Read the
[tutorial](https://example.com/tutorial), or go to [install](#install).

[![build](https://example.com/build.svg)](https://example.com/ci) <kbd>ctrl</kbd>+<kbd>c</kbd> quits.

## Install

You need `Go 1.24` or newer. Then run:

```sh
go get example.com/bloom@latest # the newest
```

> A quote goes on over more than a line, and its bar goes on beside all of it, also
> when there's a second paragraph.
>
> Like this one, with a [link](docs/setup.md#linux).

> [!WARNING]
> Version 1 isn't *stable* yet.

## Use it

1. Make a root
2. Lay out some nodes:
   - a `Row`
   - a `Column`, which can be so long that its text wraps onto the next line
     - deeper
3. Draw them

- [x] parse
- [ ] render

### Layout

```go
func (m *model) View() tea.View {
	// Keep it short.
	return m.ui.View(m.w, m.h, bloom.Text("hi"))
}
```

    no language here

| Node | What it's for | Cost |
|:-----|:-------------:|-----:|
| `Row` | puts its children side by side, and shares the room between them | 1 |
| `Column` | puts them [below](#use-it) each other | 12 |

---

#### Notes

Text with a note[^1] in it.\
A second line.

<details><summary>More</summary>
Some <b>HTML</b> &amp; so on.
</details>

[^1]: The note itself.
