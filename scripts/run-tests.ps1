$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
go test ./...
if ($LASTEXITCODE -ne 0) { throw 'Unit and mock API tests failed' }
go vet -unsafeptr=false ./...
if ($LASTEXITCODE -ne 0) { throw 'go vet failed' }
$env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
go test -c ./internal/core -o "$env:TEMP\instabox-core-windows.test.exe"
if ($LASTEXITCODE -ne 0) { throw 'Windows core test-binary cross-compilation failed' }
go test -c ./internal/appmanage -o "$env:TEMP\instabox-appmanage-windows.test.exe"
if ($LASTEXITCODE -ne 0) { throw 'Windows appmanage test-binary cross-compilation failed' }
Write-Host 'Unit, mock API, scheduler, SSH, backup, update, diagnostics, Windows core/appmanage test-binary compilation and static-analysis checks passed.' -ForegroundColor Green
