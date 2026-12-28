param(
  [string]$Addr = "127.0.0.1:8787"
)

$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot
$backendDir = Join-Path $repoRoot "backend"
$binDir = Join-Path $backendDir "bin"
$binPath = Join-Path $binDir "server.exe"

$env:ADDR = "$Addr"

Write-Host "==> Siphon Backend Launcher"
Write-Host "    Repo: `"$repoRoot`""
Write-Host "    Addr: `"http://$Addr`""

if (-not (Get-Command "yt-dlp" -ErrorAction SilentlyContinue)) {
  Write-Warning 'yt-dlp nao encontrado no PATH. Instale com: winget install --id "yt-dlp.yt-dlp" -e'
}

if (-not (Get-Command "ffmpeg" -ErrorAction SilentlyContinue)) {
  Write-Warning 'ffmpeg nao encontrado no PATH. Instale com: winget install --id "Gyan.FFmpeg" -e'
}

if (-not (Test-Path -LiteralPath "$binPath")) {
  if (-not (Get-Command "go" -ErrorAction SilentlyContinue)) {
    throw 'Go nao encontrado no PATH e backend\bin\server.exe nao existe. Instale com: winget install --id "GoLang.Go" -e'
  }
  New-Item -ItemType Directory -Force -Path "$binDir" | Out-Null
  Write-Host "==> Compilando backend Go em `"$binPath`"..."
  Push-Location -LiteralPath "$backendDir"
  try {
    go build -o "$binPath" "./cmd/server"
    if ($LASTEXITCODE -ne 0) { throw "Falha ao compilar o backend Go." }
  }
  finally {
    Pop-Location
  }
}

Write-Host "==> Iniciando Siphon em `"http://$Addr`" (Ctrl+C para parar)"
& "$binPath"
