# Siphon (Windows Desktop App + Manifest V3 Extension + Go Backend)

[Português](README.md) | [English](README.en.md)

A **Windows 64-bit (Intel & AMD) desktop app** built in **Go (Wails v2)** featuring a multi-connection download accelerator, a **16-bit orange pixel-art UI**, a custom branded installer (`.exe` / `.zip` on the GitHub **Releases** sidebar), an automatic GitHub Releases updater, and a **Manifest V3** browser extension (compatible with **Brave, Chrome, Edge, Opera, and Vivaldi**) to download **videos**, **audio** (`MP3`, `WAV`, `FLAC`, `M4A`, `OPUS` with selectable **kbps**), **full playlists** (`.zip`), and **high-resolution images**, powered by `yt-dlp` and `ffmpeg`.

## Screenshots

### Desktop App (Windows x64 — English)

![Siphon Desktop App — 16-bit Pixel Art (EN)](docs/screenshots/desktop-en.png)

### Browser Extension (Manifest V3 — English)

![Siphon Extension Popup — 16-bit Pixel Art (EN)](docs/screenshots/extension-en.png)

## Windows Download (Releases)

Download from the right-hand **Releases** sidebar at `https://github.com/Doratiotto07/siphon/releases`:

- **Installer (`.exe`):** `Siphon-Setup-v1.3.4-windows-x64.exe` (Windows 64-bit — **Intel & AMD**) — lets you choose the **install drive and folder**, create shortcuts, toggle **Start with Windows**, and upgrade cleanly while preserving your settings.
- **Portable (`.zip`):** `Siphon-v1.3.4-windows-x64-portable.zip` (Windows 64-bit — **Intel & AMD**) — extract and run `Siphon.exe`.
- **Extension (`.zip`):** `Siphon-Extension-v1.3.4.zip` — also exportable directly from inside the desktop app.

> **Important:** the desktop app runs the local Go engine (`127.0.0.1:8787`) silently in the Windows system tray and syncs language (`PT-BR` / `EN`) and settings with your browser. **Without loading the extension in your browser, Siphon cannot capture media from websites.**

To build the installer and release bundles locally on Windows:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File ".\scripts\build-release.ps1" -Version "1.3.4"
```

## Features

- **16-bit Orange Pixel Art UI:** unified gothic bronze-and-obsidian interface across the desktop app, extension popup, and in-page controls — complete with an animated bubbling pixel orb, real-time pixelated speed sparkline, spear-tip progress bars, a 16-petal stained-glass rose-window inspector, category filters, and a quick bandwidth limit slider.
- **Multi-Connection Download Accelerator (up to 16x):** persistent download queue with pause/resume, configurable bandwidth limit (`MB/s`), drive/folder picker, and automatic sorting into `Videos`, `Audio`, `Playlists`, `Images`, and `Files`.
- **Hardware Acceleration (GPU / CPU):** automatic probe for **NVIDIA (NVENC)**, **Intel (Quick Sync)**, **AMD (AMF)**, and **CPU (Intel/AMD)** with seamless fallback.
- **Automatic GitHub Releases Updater:** Windows tray notification and in-app banner whenever a new release ships, **SHA-256** integrity check against `SHA256SUMS.txt`, and an automatic post-update **What's New** modal after upgrading.
- **Silent background mode:** native Windows system tray, optional **Start with Windows** (minimized), and zero flashing CMD windows.
- **Universal media detection:** captures live streams (`HLS/M3U8`, `DASH/MPD`, `MP4`, `videoplayback`, embedded iframe players, and Shadow DOM), with a 10-minute smart cache and **WhatsApp-compatible MP4** output.
- **In-page floating controls (Shadow DOM):** appears on videos, audio players, beside YouTube's bell icon, and on hover over large images — fully toggleable by media type or per site.
- **Videos, Audio (`kbps`), Playlists (`.zip`), and Original Images:** up to `4K/2160p` video, `MP3`/`WAV`/`FLAC`/`M4A`/`OPUS` audio (`Best VBR` to `64 kbps`), full playlists bundled as `.zip`, and original-resolution images (`srcset`, Pinterest `/originals/` upgrade, optional `PNG`/`JPG` conversion).

## Requirements (any PC)

- **Go** `1.24+` (`1.27+` recommended)
- **yt-dlp** on your `PATH`
- **ffmpeg** and **ffprobe** on your `PATH`

Quick install on Windows (`winget`):

```cmd
winget install --id "GoLang.Go" -e
winget install --id "yt-dlp.yt-dlp" -e
winget install --id "Gyan.FFmpeg" -e
```

## How to start the backend on any PC

### Option 1 — Windows CMD (universal script)

From inside the repository folder (works from any directory, including paths with spaces):

```cmd
scripts\start-backend.cmd
```

Or from outside the repository:

```cmd
"C:\path\to\siphon\scripts\start-backend.cmd"
```

*(Optional custom address/port: `scripts\start-backend.cmd "127.0.0.1:8787"`.)*

### Option 2 — Windows PowerShell (universal script)

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File ".\scripts\start-backend.ps1"
```

Or directly if your execution policy allows local scripts:

```powershell
.\scripts\start-backend.ps1
```

*(Optional: `-Addr "127.0.0.1:8787"`.)*

### Option 3 — Linux / macOS (Bash)

```bash
cd "backend" && go run "./cmd/server"
```

### Verify the backend is running

```powershell
# PowerShell
Invoke-RestMethod -Uri "http://127.0.0.1:8787/api/v1/health"
```

```cmd
:: CMD
curl "http://127.0.0.1:8787/api/v1/health"
```

## How to install the extension in your browser (Manifest V3)

1. Open your browser's extensions page:
   - **Brave:** `brave://extensions`
   - **Chrome:** `chrome://extensions`
   - **Edge:** `edge://extensions`
   - **Opera:** `opera://extensions`
   - **Vivaldi:** `vivaldi://extensions`
2. Turn on **Developer mode**.
3. Click **Load unpacked**.
4. Select the **`extension`** folder inside the cloned repository.
5. Pin **Siphon** to your browser toolbar.

## How to download media

- **In-page:** click the **Baixar** button on any video (or hover over any image), pick quality/format/kbps, and download without leaving the page.
- **From the popup:** open **Siphon**, click **Carregar pagina** (or paste a URL), and switch between `Videos`, `Audio`, `Playlists`, or `Images`.

## For AI agents (Skill + MCP)

Read [AGENTS.md](AGENTS.md) and the bilingual skill [skills/siphon-install/SKILL.md](skills/siphon-install/SKILL.md) to install dependencies, start the backend, and guide users through installing the Manifest V3 extension.

### MCP server (`siphon-mcp`)

Siphon ships a zero-dependency **Go MCP server** (JSON-RPC 2.0 over `stdio`) exposing 4 tools:

- `siphon_health` — checks whether the local backend (`127.0.0.1:8787`), `yt-dlp`, and `ffmpeg` are online.
- `siphon_inspect` — detects videos, audio, playlists, and available quality options for a URL.
- `siphon_download_media` — downloads video, audio (`MP3`, `WAV`, `FLAC`, `M4A`, `OPUS` + `kbps`), or full playlists (`.zip`) straight to your Downloads folder.
- `siphon_download_image` — downloads high-resolution images (auto-upgrades Pinterest URLs to `/originals/`, optional `PNG` or `JPG` conversion).

Build the binary:

```powershell
cd "backend"
go build -o "bin\siphon-mcp.exe" "./cmd/mcp"
```

MCP config (Antigravity, Claude Code, Cursor, Codex):

```json
{
  "mcpServers": {
    "siphon": {
      "command": "C:/path/to/siphon/backend/bin/siphon-mcp.exe",
      "env": {
        "SIPHON_API_URL": "http://127.0.0.1:8787"
      }
    }
  }
}
```

## Known limitation (DRM)

Content protected by **DRM (Widevine / PlayReady / FairPlay)**, such as closed subscription video or music services, cannot be decrypted. When detected, the extension clearly reports `DRM nao suportado`.

## Security

- The backend binds strictly to `127.0.0.1:8787`.
- Standard webpage origins are blocked via CORS (`403`); only `chrome-extension://` and local loopback origins are allowed.
- URLs using `file://`, `javascript:`, `data:`, or private/loopback IP ranges are blocked (anti-SSRF).
- External tools are invoked via `exec.CommandContext` with argument slices (no shell execution).
- Optional `LOCAL_TOKEN` env var enables `X-Local-Token` authentication.

## Testing, Security & CI/CD

This repository runs exclusively on **GitHub Actions** with:

- **`backend-ci`:** `gofmt`, `go vet`, `go test -race`, `go build`, and `govulncheck`.
- **`extension-and-assets`:** `manifest.json` (MV3) validation, JS syntax checks, PNG integrity (broken/corrupt images), and README link checks.
- **`anti-malware-and-sast`:** `security-guard.mjs` (destructive commands, droppers, obfuscated JS, hardcoded secrets), **Gitleaks**, **Semgrep**, and **Trivy**.
- **`anti-sabotage-pr-guard`:** blocks deletion of critical files or mass file deletion in Pull Requests.
- **`CodeQL`:** GitHub native SAST for Go and JavaScript.
- **Dependabot:** weekly PRs to keep Go modules and GitHub Actions updated.
- **Branch protection on `main`:** requires Pull Request review from `@Doratiotto07` (`CODEOWNERS`), blocks force pushes and branch deletion.

- **Local:** `cd "backend" && go test -v "./..."`
