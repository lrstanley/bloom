<# block
#>
function Get-Thing { param([string]$Name = "x $env:PATH")
  if ($Name -eq 'it''s') { Write-Host "a ""b""" }
}
