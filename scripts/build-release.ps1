param(
    [string]$Version = "1.2.0"
)

$ErrorActionPreference = "Stop"

$Root = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$Dist = Join-Path $Root "release-dist"
$BackendDir = Join-Path $Root "backend"
$DesktopDir = Join-Path $Root "desktop"
$InstallerDir = Join-Path $Root "installer"
$ExtensionDir = Join-Path $Root "extension"

$WailsCmd = Get-Command "wails" -ErrorAction SilentlyContinue
if ($WailsCmd) {
    $WailsBin = $WailsCmd.Source
} else {
    $GoPath = (& go env GOPATH).Trim()
    $WailsBin = Join-Path $GoPath "bin\wails.exe"
}
if (-not (Test-Path $WailsBin)) {
    throw "Wails CLI not found. Install with: go install `"github.com/wailsapp/wails/v2/cmd/wails@v2.17.7`""
}

Write-Host "==> Preparing output directories for Siphon v$Version..."
if (Test-Path $Dist) { Remove-Item -Recurse -Force $Dist }
New-Item -ItemType Directory -Force -Path $Dist | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $DesktopDir "embed") | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $DesktopDir "build") | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $InstallerDir "payload") | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $InstallerDir "build") | Out-Null

# 1. Package browser extension ZIP
$ExtZipRelease = Join-Path $Dist "Siphon-Extension-v$Version.zip"
Write-Host "==> Packaging extension -> $ExtZipRelease"
Compress-Archive -Path (Join-Path $ExtensionDir "*") -DestinationPath $ExtZipRelease -Force
Copy-Item -Force $ExtZipRelease (Join-Path $DesktopDir "embed\Siphon-Extension.zip")
Copy-Item -Force (Join-Path $ExtensionDir "icons\icon128.png") (Join-Path $DesktopDir "build\appicon.png")
Copy-Item -Force (Join-Path $ExtensionDir "icons\icon128.png") (Join-Path $InstallerDir "build\appicon.png")

# 2. Build MCP server binary
$McpExe = Join-Path $BackendDir "bin\siphon-mcp.exe"
New-Item -ItemType Directory -Force -Path (Join-Path $BackendDir "bin") | Out-Null
Write-Host "==> Building siphon-mcp.exe..."
Push-Location $BackendDir
try {
    & go build -trimpath -ldflags="-s -w" -o $McpExe "./cmd/mcp"
    if ($LASTEXITCODE -ne 0) { throw "Failed to build siphon-mcp.exe" }
} finally {
    Pop-Location
}

# 3. Build Desktop App (Wails v2 -> Siphon.exe)
Write-Host "==> Building Siphon.exe (Wails v2)..."
Push-Location $DesktopDir
try {
    & go mod tidy
    if ($LASTEXITCODE -ne 0) { throw "desktop go mod tidy failed" }
    & $WailsBin build -clean
    if ($LASTEXITCODE -ne 0) { throw "desktop wails build failed" }
} finally {
    Pop-Location
}
$DesktopExe = Join-Path $DesktopDir "build\bin\Siphon.exe"
if (-not (Test-Path $DesktopExe)) {
    throw "Expected $DesktopExe was not produced."
}

# 4. Stage payload and build custom branded installer (Wails v2 -> Siphon-Setup.exe)
$PayloadDir = Join-Path $InstallerDir "payload"
Get-ChildItem -Path $PayloadDir -Force -ErrorAction SilentlyContinue | Remove-Item -Recurse -Force
Copy-Item -Force $DesktopExe (Join-Path $PayloadDir "Siphon.exe")
Copy-Item -Force $McpExe (Join-Path $PayloadDir "siphon-mcp.exe")
Copy-Item -Force $ExtZipRelease (Join-Path $PayloadDir "Siphon-Extension.zip")

Write-Host "==> Building Siphon-Setup.exe (Wails v2 custom installer)..."
Push-Location $InstallerDir
try {
    & go mod tidy
    if ($LASTEXITCODE -ne 0) { throw "installer go mod tidy failed" }
    & $WailsBin build -clean
    if ($LASTEXITCODE -ne 0) { throw "installer wails build failed" }
} finally {
    Pop-Location
}
$SetupExeSrc = Join-Path $InstallerDir "build\bin\Siphon-Setup.exe"
if (-not (Test-Path $SetupExeSrc)) {
    throw "Expected $SetupExeSrc was not produced."
}
$SetupExeRelease = Join-Path $Dist "Siphon-Setup-v$Version-windows-amd64.exe"
Copy-Item -Force $SetupExeSrc $SetupExeRelease

# 5. Build Portable ZIP package
$StagePortable = Join-Path $Dist "portable-stage"
New-Item -ItemType Directory -Force -Path $StagePortable | Out-Null
Copy-Item -Force $DesktopExe (Join-Path $StagePortable "Siphon.exe")
Copy-Item -Force $McpExe (Join-Path $StagePortable "siphon-mcp.exe")
Copy-Item -Force $ExtZipRelease (Join-Path $StagePortable "Siphon-Extension.zip")
if (Test-Path (Join-Path $Root "README.md")) { Copy-Item -Force (Join-Path $Root "README.md") $StagePortable }
if (Test-Path (Join-Path $Root "README.en.md")) { Copy-Item -Force (Join-Path $Root "README.en.md") $StagePortable }

$PortableZip = Join-Path $Dist "Siphon-v$Version-windows-amd64-portable.zip"
Write-Host "==> Creating portable archive -> $PortableZip"
Compress-Archive -Path (Join-Path $StagePortable "*") -DestinationPath $PortableZip -Force
Remove-Item -Recurse -Force $StagePortable

# 6. Write SHA256SUMS.txt
$SumsPath = Join-Path $Dist "SHA256SUMS.txt"
$Lines = @()
Get-ChildItem -Path $Dist -File | Sort-Object Name | ForEach-Object {
    $Hash = (Get-FileHash -Path $_.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
    $Lines += "$Hash  $($_.Name)"
}
Set-Content -Path $SumsPath -Value ($Lines -join "`n") -Encoding UTF8

Write-Host "==> Release artifacts ready in ${Dist}:"
Get-ChildItem -Path $Dist -File | Select-Object Name, Length | Format-Table -AutoSize
