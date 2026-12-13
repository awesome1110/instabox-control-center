$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
go test ./internal/core ./internal/sshconfig
if ($LASTEXITCODE -ne 0) { throw 'Unit and mock API tests failed' }
go vet ./internal/core ./internal/sshconfig
if ($LASTEXITCODE -ne 0) { throw 'go vet failed' }
Write-Host 'All core, SSH, scheduler and API mock tests passed.' -ForegroundColor Green
