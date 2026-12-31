// c
package app;
@:keep class Main extends Base {
  static public function main():Void {
    var n = 0xFF; #if js trace('n: $n ${n + 1}'); #end
    if (~/a+/i.match("a\n")) return;
  }
}
