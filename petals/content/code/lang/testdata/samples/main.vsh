// c
module main
import os
struct Point { mut: x int }
fn (p Point) add(n int) int { return p.x + n }
fn main() {
	name := 'a'
	println('hi $name ${1 + 2}')
	if name in ['a'] { return }
}
