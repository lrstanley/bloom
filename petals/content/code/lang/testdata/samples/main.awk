#!/usr/bin/awk -f
BEGIN { FS = ":"; n = 0 }
/^root/ && $3 > 10 { print $1, NF; n++ }
function add(a, b) { return a + b } # c
END { printf "%d\n", add(n, 1.5) }
