const std = @import("std");
pub fn main() !void {
    var x: u32 = 0b101; // c
    std.debug.print("hi {s}\n", .{"x"});
}
