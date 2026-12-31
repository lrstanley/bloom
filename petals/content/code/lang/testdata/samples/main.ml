(* a (* b *) *)
open Printf
type 'a tree = Leaf | Node of 'a * 'a tree
let rec size = function
  | Leaf -> 0
  | Node (_, t) -> 1 + size t
let () = printf "%d\n" (size Leaf); let c' = 'c' in ignore c'
