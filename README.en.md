# Siphon (Brave Extension + Go Backend)

[Português](README.md) | [English](README.en.md)

A **Manifest V3** extension for **Brave** paired with a local **Go** backend (`127.0.0.1:8787`) to download **videos**, **audio** (`MP3`, `WAV`, `FLAC`, `M4A`, `OPUS` with selectable **kbps**), **full playlists** (`.zip`), and **high-resolution images**, powered by `yt-dlp` and `ffmpeg`.

## Features

- **In-page floating button (Shadow DOM):** appears in the top-right corner of visible videos (`>= 180×120px`) and on hover over large images (`>= 180×140px`).
- **Full popup UI:** load the active tab or paste any URL, filter tabs with live counts (`All`, `Videos`, `Audio`, `Playlists`, `Images`), and `16:9` thumbnails.
- **Best video quality:** automatically picks `bestvideo*+bestaudio/best` (remuxed to `mp4` with automatic `mkv` fallback) or lets you pick any available resolution (`2160p 4K`, `1080p`, `720p`, etc.).
- **Audio formats & kbps bitrate:** `MP3`, `WAV` (lossless), `FLAC` (lossless), `M4A`, and `OPUS`, with selectable bitrate (`Best VBR`, `320`, `256`, `192`, `128`, `96`, `64 kbps`).
- **Playlists bundled as `.zip`:** detects video and audio playlists (YouTube, YouTube Music, SoundCloud, Bandcamp, etc.), tracks item progress (`Item X/Y`), and downloads a single `.zip` archive.
- **Original-resolution images:** selects the highest-resolution `srcset` entry, upgrades Pinterest URLs to `/originals/` with safe fallback, and supports optional `PNG` or `JPG` conversion.

## Local requirements

- **Go** `1.24+`
- **yt-dlp** on your `PATH`
- **ffmpeg** and **ffprobe** on your `PATH`

## Getting started

### 1. Start the Go backend

```powershell
.\scripts\start-backend.ps1
```

Verify at `http://127.0.0.1:8787/api/v1/health`.

### 2. Load the extension in Brave

1. Open `brave://extensions`.
2. Enable **Developer mode** (top right).
3. Click **Load unpacked** and select the `extension/` folder.
4. Pin **Siphon** to your Brave toolbar.

### 3. Download media

- **In-page:** click the **Baixar** button on any video (or hover over any image), pick quality/format/kbps, and download without leaving the page.
- **From the popup:** open **Siphon**, click **Carregar pagina** (or paste a URL), and switch between `Videos`, `Audio`, `Playlists`, or `Images`.

## Known limitation (DRM)

Content protected by **DRM (Widevine / PlayReady / FairPlay)**, such as closed subscription video or music services, cannot be decrypted. When detected, the extension clearly reports `DRM nao suportado`.

## Security

- The backend binds strictly to `127.0.0.1:8787`.
- Standard webpage origins are blocked via CORS (`403`); only `chrome-extension://` and local loopback origins are allowed.
- URLs using `file://`, `javascript:`, `data:`, or private/loopback IP ranges are blocked (anti-SSRF).
- External tools are invoked via `exec.CommandContext` with argument slices (no shell execution).
- Optional `LOCAL_TOKEN` env var enables `X-Local-Token` authentication.

## Testing, Security & CI/CD

This repository runs **GitHub Actions** with:

- **`backend-ci`:** `gofmt`, `go vet`, `go test -race`, `go build`, and `govulncheck`.
- **`extension-and-assets`:** `manifest.json` (MV3) validation, JS syntax checks, PNG integrity (broken/corrupt images), and README link checks.
- **`anti-malware-and-sast`:** `security-guard.mjs` (destructive commands, droppers, obfuscated JS, hardcoded secrets), **Gitleaks**, **Semgrep**, and **Trivy**.
- **`anti-sabotage-pr-guard`:** blocks deletion of critical files or mass file deletion in Pull Requests.
- **`CodeQL`:** GitHub native SAST for Go and JavaScript.
- **Dependabot:** weekly PRs to keep Go modules and GitHub Actions updated.
- **Branch protection on `main`:** requires Pull Request review from `@Doratiotto07` (`CODEOWNERS`), blocks force pushes and branch deletion.

- **Local:** `cd "backend" && go test -v "./..."`
