$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
$version = (Get-Content .\VERSION -Raw).Trim()
$exe = Join-Path (Get-Location) "dist\InstaBoxControlCenter_v$version.exe"
if (!(Test-Path $exe)) { throw "Missing executable: $exe" }
$bytes = [IO.File]::ReadAllBytes($exe)
if ($bytes.Length -lt 1MB) { throw 'Executable is unexpectedly small.' }
if ($bytes[0] -ne 0x4D -or $bytes[1] -ne 0x5A) { throw 'Output is not a Windows PE executable.' }
$peOffset = [BitConverter]::ToInt32($bytes, 0x3c)
if ($peOffset -lt 64 -or $peOffset + 6 -ge $bytes.Length) { throw 'Invalid PE header offset.' }
if ($bytes[$peOffset] -ne 0x50 -or $bytes[$peOffset+1] -ne 0x45 -or $bytes[$peOffset+2] -ne 0 -or $bytes[$peOffset+3] -ne 0) { throw 'Invalid PE signature.' }
$machine = [BitConverter]::ToUInt16($bytes, $peOffset + 4)
if ($machine -ne 0x8664) { throw ('Expected AMD64 PE machine type 0x8664, got 0x{0:X4}' -f $machine) }
$actualHash = (Get-FileHash $exe -Algorithm SHA256).Hash.ToLowerInvariant()
$hashFile = "$exe.sha256"
if (!(Test-Path $hashFile)) { throw 'Missing SHA-256 sidecar.' }
$expectedHash = ((Get-Content $hashFile -Raw).Trim() -split '\s+')[0].ToLowerInvariant()
if ($actualHash -ne $expectedHash) { throw 'SHA-256 sidecar does not match the executable.' }
Write-Host "Verified Windows x64 executable v$version`: $exe ($([math]::Round($bytes.Length / 1MB, 2)) MiB)" -ForegroundColor Green
Write-Host "SHA-256: $actualHash" -ForegroundColor Cyan
