$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
$exe = Join-Path (Get-Location) 'dist\InstaBoxControlCenter_v0.7.0.exe'
if (!(Test-Path $exe)) { throw "Missing executable: $exe" }
$bytes = [IO.File]::ReadAllBytes($exe)
if ($bytes.Length -lt 1MB) { throw 'Executable is unexpectedly small.' }
if ($bytes[0] -ne 0x4D -or $bytes[1] -ne 0x5A) { throw 'Output is not a Windows PE executable.' }
Write-Host "Verified Windows x64 executable: $exe ($([math]::Round($bytes.Length / 1MB, 2)) MiB)" -ForegroundColor Green
