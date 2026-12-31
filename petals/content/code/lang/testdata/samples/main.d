// c
/+ a +/
import std.stdio;
@safe struct Point { int x; }
void main(string[] args) {
    auto n = 0xFF + 1_000;
    writeln("n: %s\n", n, 'a', `raw\`);
    foreach (i; 0 .. 3) if (i is null) return;
}
