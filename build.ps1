# Builds the single-binary:
#   1. builds e Go binary -> claude-proxy.exe
#
# Usage:  ./build.ps1

Write-Host "==> Building Go binary..." -ForegroundColor Cyan
go build -o claude-proxy.exe .

Write-Host "==> Done. Run with: ./claude-proxy.exe" -ForegroundColor Green
