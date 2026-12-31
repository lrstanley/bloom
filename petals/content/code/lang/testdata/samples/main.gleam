// c
import gleam/io
pub type User { User(name: String, age: Int) }
@external(erlang, "a", "b")
pub fn main() {
  let n = 1_000
  case n { 1 -> Ok("a\n") _ -> Error(Nil) } |> io.debug
}
