# Siphon (Extensão Brave + Backend Go)

[Português](README.md) | [English](README.en.md)

Extensão **Manifest V3** para o **Brave** integrada a um backend local em **Go** (`127.0.0.1:8787`) para baixar **vídeos**, **áudios** (`MP3`, `WAV`, `FLAC`, `M4A`, `OPUS` com escolha de **kbps**), **playlists inteiras** (`.zip`) e **imagens** em alta resolução, usando `yt-dlp` e `ffmpeg`.

## Recursos

- **Botão direto na página (Shadow DOM):** aparece no canto superior direito de vídeos (`>= 180×120px`) e ao passar o mouse sobre imagens grandes (`>= 180×140px`).
- **Popup completo:** campo para carregar a aba atual ou colar qualquer URL, abas com contagem real (`Todos`, `Videos`, `Audio`, `Playlists`, `Imagens`) e miniaturas `16:9`.
- **Vídeos na melhor qualidade:** seleção automática de `bestvideo*+bestaudio/best` (com remux para `mp4` e fallback para `mkv`) ou escolha manual da resolução disponível (`2160p 4K`, `1080p`, `720p`, etc.).
- **Áudio com formato e kbps configuráveis:** `MP3`, `WAV` (sem perda), `FLAC` (sem perda), `M4A` e `OPUS`, com taxa de bits selecionável (`Melhor VBR`, `320`, `256`, `192`, `128`, `96`, `64 kbps`).
- **Playlists em `.zip`:** detecta playlists de vídeo ou áudio (YouTube, YouTube Music, SoundCloud, Bandcamp, etc.), baixa tudo com progresso por faixa (`Item X/Y`) e entrega um único `.zip`.
- **Imagens em resolução original:** suporte a `srcset`, upgrade automático para `/originals/` no Pinterest (com fallback) e conversão opcional para `PNG` ou `JPG`.

## Requisitos locais

- **Go** `1.24+`
- **yt-dlp** no `PATH`
- **ffmpeg** e **ffprobe** no `PATH`

## Como usar

### 1. Iniciar o backend em Go

```powershell
.\scripts\start-backend.ps1
```

Confirme em `http://127.0.0.1:8787/api/v1/health`.

### 2. Carregar a extensão no Brave

1. Abra `brave://extensions`.
2. Ative o **Modo do desenvolvedor** (canto superior direito).
3. Clique em **Carregar sem compactação** e selecione a pasta `extension/`.
4. Fixe o ícone **Siphon** na barra do Brave.

### 3. Baixar mídia

- **Direto na página:** clique no botão **Baixar** no vídeo (ou passe o mouse sobre uma imagem), escolha qualidade/formato/kbps e baixe sem sair da página.
- **Pelo popup:** clique em **Siphon**, clique em **Carregar pagina** (ou cole uma URL) e escolha entre `Videos`, `Audio`, `Playlists` ou `Imagens`.

## Limitação conhecida (DRM)

Sites protegidos por **DRM (Widevine / PlayReady / FairPlay)**, como plataformas fechadas de assinatura de vídeo ou música, não podem ser descriptografados. Nesses casos a extensão informa `DRM nao suportado`.

## Segurança

- O backend escuta apenas em `127.0.0.1:8787`.
- Origens web comuns são bloqueadas via CORS (`403`); apenas `chrome-extension://` e loopback local são aceitos.
- URLs com `file://`, `javascript:`, `data:` ou IPs privados/loopback são bloqueadas (anti-SSRF).
- Nenhum comando é executado via shell (`exec.CommandContext` com slice de argumentos).
- Suporta `LOCAL_TOKEN` opcional para exigir o header `X-Local-Token`.

## Testes, Segurança e CI/CD

Este repositório usa **GitHub Actions** com:

- **`backend-ci`:** `gofmt`, `go vet`, `go test -race`, `go build` e `govulncheck`.
- **`extension-and-assets`:** validação do `manifest.json` (MV3), sintaxe JS, integridade de PNGs (imagens quebradas/corrompidas) e links do README.
- **`anti-malware-and-sast`:** `security-guard.mjs` (comandos destrutivos, droppers, ofuscação JS e segredos), **Gitleaks**, **Semgrep** e **Trivy**.
- **`anti-sabotage-pr-guard`:** bloqueia remoção de arquivos críticos ou exclusão em massa em Pull Requests.
- **`CodeQL`:** análise estática nativa do GitHub para Go e JavaScript.
- **Dependabot:** PRs semanais para atualizar dependências Go e GitHub Actions.
- **Proteção da branch `main`:** exige Pull Request com aprovação do `@Doratiotto07` (`CODEOWNERS`), bloqueia force-push e exclusão da branch.

- **Local:** `cd "backend" && go test -v "./..."`
