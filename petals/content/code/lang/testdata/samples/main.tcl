# c
proc add {a b} {
    return [expr {$a + $b}]
}
set n 1.5
if {$n > 1} { puts "n: $n\n" } else { ns::go }
