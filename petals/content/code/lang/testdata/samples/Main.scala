object Main extends App {
  case class P(x: Int)
  def run[A](a: A): Unit = println(s"${a.x} b")
}
