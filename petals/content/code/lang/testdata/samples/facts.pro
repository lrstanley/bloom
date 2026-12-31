% c
:- module(facts, [parent/2]).
parent(tom, 'Bob').
ancestor(X, Y) :- parent(X, Z), ancestor(Z, Y), N is 1 + 2.
/* a */
