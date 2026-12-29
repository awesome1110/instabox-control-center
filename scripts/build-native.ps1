$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$version = (Get-Content .\VERSION -Raw).Trim()
if ($version -notmatch '^\d+\.\d+\.\d+([-.][A-Za-z0-9.-]+)?$') { throw "Invalid VERSION value: $version" }
$coreVersion = Select-String -Path .\internal\core\core.go -Pattern '^const Version = "([^"]+)"$'
if (!$coreVersion -or $coreVersion.Matches[0].Groups[1].Value -ne $version) { throw 'VERSION and internal/core Version constant do not match.' }

go test ./...
if ($LASTEXITCODE -ne 0) { throw 'Go tests failed' }
go vet -unsafeptr=false ./...
if ($LASTEXITCODE -ne 0) { throw 'Go vet failed' }
New-Item -ItemType Directory -Force dist | Out-Null
$versioned = "dist\InstaBoxControlCenter_v$version.exe"
go build -trimpath -ldflags '-s -w -H=windowsgui' -o $versioned ./cmd/native
if ($LASTEXITCODE -ne 0) { throw 'Windows x64 build failed' }
Copy-Item $versioned 'dist\InstaBoxControlCenter.exe' -Force
Copy-Item resources\instabox-control-center.ico dist\instabox-control-center.ico -Force
Copy-Item resources\instabox-control-center.png dist\instabox-control-center.png -Force
$hash = (Get-FileHash $versioned -Algorithm SHA256).Hash.ToLowerInvariant()
[IO.File]::WriteAllText("$versioned.sha256", "$hash  InstaBoxControlCenter_v$version.exe", [Text.Encoding]::ASCII)
Write-Host "Built $versioned" -ForegroundColor Green
Write-Host "SHA-256: $hash" -ForegroundColor Cyan
