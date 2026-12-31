module Main where
-- c
{- a -}
import Prelude
data Shape = Circle Number | Square
area :: Shape -> Number
area = case _ of
  Circle r -> r * 2.0
  _ -> 1.0
main = log ("a\n" <> show true)
