@echo off
setlocal EnableExtensions
chcp 65001 >nul

set "SCRIPT_DIR=%~dp0"
for %%I in ("%SCRIPT_DIR%..") do set "REPO_ROOT=%%~fI"
set "BACKEND_DIR=%REPO_ROOT%\backend"
set "BIN_DIR=%BACKEND_DIR%\bin"
set "BIN_PATH=%BIN_DIR%\server.exe"
set "ADDR=%~1"
if "%ADDR%"=="" set "ADDR=127.0.0.1:8787"

echo ==> Siphon Backend Launcher
echo     Repo: "%REPO_ROOT%"
echo     Addr: "http://%ADDR%"

where "yt-dlp" >nul 2>&1
if errorlevel 1 (
  echo [AVISO/WARN] "yt-dlp" nao encontrado no PATH.
  echo   Instale com: winget install --id "yt-dlp.yt-dlp" -e
)

where "ffmpeg" >nul 2>&1
if errorlevel 1 (
  echo [AVISO/WARN] "ffmpeg" nao encontrado no PATH.
  echo   Instale com: winget install --id "Gyan.FFmpeg" -e
)

if not exist "%BIN_PATH%" (
  where "go" >nul 2>&1
  if errorlevel 1 (
    echo [ERRO/ERROR] "go" nao encontrado no PATH e "%BIN_PATH%" nao existe.
    echo   Instale o Go com: winget install --id "GoLang.Go" -e
    exit /b 1
  )
  if not exist "%BIN_DIR%" mkdir "%BIN_DIR%"
  echo ==> Compilando backend Go em "%BIN_PATH%"...
  pushd "%BACKEND_DIR%"
  go build -o "%BIN_PATH%" "./cmd/server"
  if errorlevel 1 (
    popd
    echo [ERRO/ERROR] Falha ao compilar o backend Go.
    exit /b 1
  )
  popd
)

echo ==> Iniciando Siphon em "http://%ADDR%" (Ctrl+C para parar)
"%BIN_PATH%"
endlocal
