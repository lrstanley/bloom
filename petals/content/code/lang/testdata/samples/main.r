add <- function(x, y = NULL) { # c
  x + sum(y, na.rm = TRUE) + 1.5e3
}
