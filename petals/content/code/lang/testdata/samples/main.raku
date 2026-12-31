# c
class Point { has $.x; method add($n) { $!x + $n } }
sub greet(Str $name) { say "hi $name {1 + 2}"; }
my @list = 1, 2; for @list -> $i { greet('a') if $i > 1 }
