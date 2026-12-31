# frozen
=begin
block
=end
class User < Base
  attr_reader :name
  def valid?(x = nil)
    @name =~ /a[b\/]c/i && puts("hi #{name.map { |x| x }} \n")
    sql = <<~SQL
      select 1
    SQL
    { key: :value, "a" => Foo::BAR }
  end
end
