; c
(define (fact n)
  (if (<= n 1) 1 (* n (fact (- n 1)))))
#| a |#
(let ([x #t] [y "a\n"]) (display x) (set! y 'sym))
