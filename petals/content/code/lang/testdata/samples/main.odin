// c
package main
import "core:fmt"
Point :: struct { x: f32 }
main :: proc() {
	p := Point{x = 1.5}
	#partial switch p.x { case: }
	if p.x > 1 && true { fmt.println("a\n", 'c') }
}
