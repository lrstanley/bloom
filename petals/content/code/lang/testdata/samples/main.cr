# c
require "json"
class Point < Base
  property x : Int32
  @y = 1.5_f64
  def add(other : Point) : Point
    puts "x: #{other.x}" unless other.nil?
    Point.new(@x + 1, :sym)
  end
end
