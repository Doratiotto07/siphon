param(
  [string]$Size = "small",
  [string]$Image = "debian-13-dev",
  [string]$AutoStop = "30m",
  [string]$Branch = "main",
  [switch]$NoPush
)

$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
$runId = [DateTimeOffset]::UtcNow.ToUnixTimeSeconds()
$tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) "bvd-ci-$runId"
$keyPath = Join-Path $tmpDir "guara_ci"
$tarPath = Join-Path $tmpDir "repo.tar.gz"
$vmId = ""

Set-Location -LiteralPath "$repoRoot"

try {
  Write-Host "==> Validando autenticacao no Guara.run..."
  guara whoami
  if ($LASTEXITCODE -ne 0) {
    throw "Falha na autenticacao do Guara CLI. Autentique com: guara login --api-key `"<SUA_CHAVE>`""
  }

  $sourceSha = "local"
  if (Test-Path -LiteralPath ".git") {
    $sourceSha = (git rev-parse --short "HEAD").Trim()
  }

  New-Item -ItemType Directory -Force -Path "$tmpDir" | Out-Null
  Write-Host "==> Gerando chave SSH efemera..."
  cmd /c "ssh-keygen -t ed25519 -N `"`" -f `"$keyPath`" -q"
  if ($LASTEXITCODE -ne 0) { throw "Falha ao gerar chave SSH efemera." }

  Write-Host "==> Criando VM efemera no Guara.run ($Size / $Image / auto-stop $AutoStop)..."
  $vmId = (guara vm create `
    --name "bvd-ci-$runId" `
    --image "$Image" `
    --size "$Size" `
    --ssh-key "${keyPath}.pub" `
    --auto-stop "$AutoStop" `
    --idempotency-key "bvd-ci-$runId" `
    --wait `
    --timeout "300" `
    --quiet).Trim()
  if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($vmId)) {
    throw "Falha ao criar VM no Guara.run."
  }
  Write-Host "VM pronta: $vmId"

  Write-Host "==> Enviando projeto para a VM..."
  tar -czf "$tarPath" --exclude=".git" --exclude="dist" --exclude="backend/bin" "."
  if ($LASTEXITCODE -ne 0) { throw "Falha ao compactar projeto." }

  guara vm cp "$tarPath" "${vmId}:/home/guara/repo.tar.gz"
  if ($LASTEXITCODE -ne 0) { throw "Falha ao enviar tarball para a VM." }

  guara vm exec "$vmId" "--" "mkdir -p '/home/guara/app' && tar -xzf '/home/guara/repo.tar.gz' -C '/home/guara/app' && chmod +x '/home/guara/app/scripts/ci.sh'"
  if ($LASTEXITCODE -ne 0) { throw "Falha ao extrair codigo na VM." }

  Write-Host "==> Executando CI/CD dentro da VM (modo detach)..."
  $execId = (guara vm exec "$vmId" `
    --cwd "/home/guara/app" `
    --env "SOURCE_SHA=$sourceSha" `
    --detach `
    --quiet `
    "--" "bash 'scripts/ci.sh'").Trim()
  if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($execId)) {
    throw "Falha ao iniciar scripts/ci.sh na VM."
  }

  while ($true) {
    $raw = (guara vm exec "$vmId" --id "$execId" --json) | Out-String
    if (-not $raw.Trim()) {
      throw "Resposta vazia ao consultar exec $execId."
    }
    $result = $raw | ConvertFrom-Json
    if ("$($result.data.status)" -ne "running") {
      if ($result.data.stdout) { Write-Host "$($result.data.stdout)" }
      if ($result.data.stderr) { Write-Warning "$($result.data.stderr)" }
      if ($result.data.exit_code -ne 0) {
        throw "CI/CD falhou na VM com exit code $($result.data.exit_code)."
      }
      break
    }
    Start-Sleep -Seconds 5
  }

  New-Item -ItemType Directory -Force -Path "dist" | Out-Null
  guara vm cp "${vmId}:/home/guara/app/dist/build-result.txt" "dist/build-result.txt"
  Get-Content -LiteralPath "dist/build-result.txt"

  if (-not $NoPush -and (Test-Path -LiteralPath ".git")) {
    git add "dist/build-result.txt"
    git diff --cached --quiet
    if ($LASTEXITCODE -ne 0) {
      git commit -m "chore: update validated build result ($sourceSha)"
      git push "origin" "$Branch"
    }
  }
}
finally {
  if ($vmId -ne "") {
    Write-Host "==> Excluindo VM efemera $vmId..."
    guara vm delete "$vmId" --yes
  }
  if (Test-Path -LiteralPath "$tmpDir") {
    Remove-Item -Recurse -Force -LiteralPath "$tmpDir"
  }
}
