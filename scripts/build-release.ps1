$ErrorActionPreference = 'Stop'
& (Join-Path $PSScriptRoot 'build-native.ps1')
if ($LASTEXITCODE -ne 0) { throw 'Native release build failed' }
