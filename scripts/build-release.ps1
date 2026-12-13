$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
& .\scripts\build-native.ps1
if ($LASTEXITCODE -ne 0) { throw 'Build failed' }
