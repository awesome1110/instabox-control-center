$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
go test ./internal/core ./internal/sshconfig ./internal/portable ./internal/startup
if ($LASTEXITCODE -ne 0) { throw 'Tests failed' }
New-Item -ItemType Directory -Force dist | Out-Null
go build -trimpath -ldflags '-s -w -H=windowsgui' -o dist/InstaBoxControlCenter_v0.9.2.exe ./cmd/native
if ($LASTEXITCODE -ne 0) { throw 'Windows x64 build failed' }
Copy-Item resources\instabox-control-center.ico dist\instabox-control-center.ico -Force
Copy-Item resources\instabox-control-center.png dist\instabox-control-center.png -Force
Write-Host 'Built dist\InstaBoxControlCenter_v0.9.2.exe' -ForegroundColor Green
