# c
def add2(f): . + f;
.items[] | select(.n > 1 and .on == true) | {name: .name, v: $x}
| "a \(.n + 1)" | @base64
