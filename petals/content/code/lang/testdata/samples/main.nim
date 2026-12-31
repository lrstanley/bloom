# c
#[ a #[ b ]# ]#
import std/strformat
type Point = object
  x: int
proc add(a, b: int): int {.inline.} =
  result = a + b
if add(1, 0xFF'i32) > 1: echo fmt"n {a}", r"\d", "a\n"
