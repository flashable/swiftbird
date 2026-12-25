$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")
New-Item -ItemType Directory -Force -Path "dist\windows" | Out-Null
Write-Host "[build-win] Building swiftbird-core.exe (Windows amd64)..."
$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags="-s -w" -o "dist\windows\swiftbird-core.exe" .\cmd\swiftbird-core
Write-Host "[build-win] Output: dist\windows\swiftbird-core.exe"
