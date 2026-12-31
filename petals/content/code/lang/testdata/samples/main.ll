; c
@.str = private constant [4 x i8] c"%d\0A\00"
define i32 @main(i32 %n) #0 {
entry:
  %1 = add nsw i32 %n, 1
  %2 = call i32 @printf(ptr @.str, i32 %1), !dbg !7
  br label %exit
}
