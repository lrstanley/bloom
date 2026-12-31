# c
class web($port = 80) {
  package { 'nginx': ensure => installed }
  if $port > 1 { notify { "on ${port}": } }
  file { '/etc/a': content => "x\n", mode => '0644' }
}
