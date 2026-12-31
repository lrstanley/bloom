// c
@react.component
let make = (~name: string) => {
  let n = 1.5
  switch name { | "a\n" => Some(`x ${name}`) | _ => None }
}
type t = {mutable x: int}
