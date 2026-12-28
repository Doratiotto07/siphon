param(
  [string]$Addr = "127.0.0.1:8787"
)

$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot
$backendDir = Join-Path $repoRoot "backend"
$binPath = Join-Path $backendDir "bin\server.exe"

$env:ADDR = "$Addr"

if (-not (Test-Path -LiteralPath "$binPath")) {
  Write-Host "==> Compilando backend Go..."
  Set-Location -LiteralPath "$backendDir"
  go build -o "$binPath" "./cmd/server"
  if ($LASTEXITCODE -ne 0) { throw "Falha ao compilar o backend Go." }
}

Write-Host "==> Iniciando VideoGrab backend em http://$Addr"
& "$binPath"
