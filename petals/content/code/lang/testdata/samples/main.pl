#!/usr/bin/perl
use strict;
my ($x, @list) = (1, qw(a b)); # c
sub run { my $s = "hi $x->{a} @list\n"; return $s =~ /a.b/i; }
print $#list, $hash{key};
