param(
  [Parameter(Mandatory=$true)][string]$PrivateKeyPath,
  [Parameter(Mandatory=$true)][string]$PayloadPath,
  [Parameter(Mandatory=$true)][string]$OutputPath
)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
if (!(Test-Path $PrivateKeyPath)) { throw "Private signing key not found: $PrivateKeyPath" }
if (!(Test-Path $PayloadPath)) { throw "Manifest payload not found: $PayloadPath" }
go run ./cmd/signmanifest -key $PrivateKeyPath -payload $PayloadPath -out $OutputPath
if ($LASTEXITCODE -ne 0) { throw 'Manifest signing failed.' }
Write-Host "Signed manifest created: $OutputPath" -ForegroundColor Green
