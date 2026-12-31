// c
local lib = import 'lib.libsonnet';
local f(x) = x + 1;
{
  name: 'a %s' % 'b',
  n: f(2), # c
  on:: if self.n > 1 then true else null,
}
