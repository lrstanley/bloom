;; c
(module (; a (; b ;) ;)
  (func $add (export "add") (param $a i32) (result i32)
    local.get $a
    i32.const 0xFF
    i32.add)
  (memory 1))
