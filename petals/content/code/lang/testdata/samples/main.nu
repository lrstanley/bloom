# c
def greet [name: string, --loud] {
    let n = 1; mut m = $n + 2
    if $loud { $"hi ($name)" | str upcase } else { "a\n" }
}
ls | where size > 10kb | sort-by name
