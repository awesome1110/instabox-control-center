$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'

go test ./...
if ($LASTEXITCODE -ne 0) { throw 'Go tests failed' }
go vet -unsafeptr=false ./...
if ($LASTEXITCODE -ne 0) { throw 'Go vet failed' }
New-Item -ItemType Directory -Force dist | Out-Null
$versioned = 'dist\InstaBoxControlCenter_v1.0.1.exe'
go build -trimpath -ldflags '-s -w -H=windowsgui' -o $versioned ./cmd/native
if ($LASTEXITCODE -ne 0) { throw 'Windows x64 build failed' }
Copy-Item $versioned 'dist\InstaBoxControlCenter.exe' -Force
Copy-Item resources\instabox-control-center.ico dist\instabox-control-center.ico -Force
Copy-Item resources\instabox-control-center.png dist\instabox-control-center.png -Force
$hash = (Get-FileHash $versioned -Algorithm SHA256).Hash.ToLowerInvariant()
[IO.File]::WriteAllText("$versioned.sha256", "$hash  InstaBoxControlCenter_v1.0.1.exe", [Text.Encoding]::ASCII)
Write-Host "Built $versioned" -ForegroundColor Green
Write-Host "SHA-256: $hash" -ForegroundColor Cyan
