// c
module App.Main
(* a (* b *) *)
open System
type Shape = Circle of float | Square of side: float
let rec area (s: Shape) : float =
    match s with
    | Circle r -> Math.PI * r ** 2.0
    | Square x when x > 1.0 -> printfn "%d" 1; x
let msg = $"n {area}"
