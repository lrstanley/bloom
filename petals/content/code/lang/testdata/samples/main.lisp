;; c
#| a #| b |# |#
(defun fact (n &optional (acc 1))
  "docs"
  (if (<= n 1) acc (fact (- n 1) (* n acc))))
(defvar *debug* nil)
(format t "~a~%" (list :key 'sym 1.5))
