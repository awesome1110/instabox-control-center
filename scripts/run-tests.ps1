$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
go test ./...
if ($LASTEXITCODE -ne 0) { throw 'Unit and mock API tests failed' }
go vet ./...
if ($LASTEXITCODE -ne 0) { throw 'go vet failed' }
Write-Host 'All unit, mock API, scheduler, SSH, backup and static-analysis checks passed.' -ForegroundColor Green
