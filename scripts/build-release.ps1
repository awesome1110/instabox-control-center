$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
& .\scripts\build-native.ps1
if ($LASTEXITCODE -ne 0) { throw 'Build failed' }
& .\scripts\verify-package.ps1
if ($LASTEXITCODE -ne 0) { throw 'Package verification failed' }
$version = (Get-Content .\VERSION -Raw).Trim()
Write-Host "InstaBox Control Center v$version Windows x64 release build completed." -ForegroundColor Green
