# Siphon (App Desktop Windows + Extensão Manifest V3 + Backend Go)

[Português](README.md) | [English](README.en.md)

Aplicativo desktop para **Windows 64 bits (Intel e AMD)** em **Go (Wails v2)** com acelerador de downloads multi-conexão, visual em **pixel art 16-bit laranja**, instalador personalizado (`.exe` / `.zip` na barra lateral **Releases** do GitHub), atualizador automático via GitHub Releases + extensão **Manifest V3** (compatível com **Brave, Chrome, Edge, Opera e Vivaldi**) para baixar **vídeos**, **áudios** (`MP3`, `WAV`, `FLAC`, `M4A`, `OPUS` com escolha de **kbps**), **playlists inteiras** (`.zip`) e **imagens** em alta resolução, usando `yt-dlp` e `ffmpeg`.

## Capturas de tela

### Aplicativo Desktop (Windows x64 — PT-BR)

![Siphon Desktop App — Pixel Art 16-bit (PT-BR)](docs/screenshots/desktop-pt-br.png)

### Extensão do Navegador (Manifest V3 — PT-BR)

![Siphon Extensao Popup — Pixel Art 16-bit (PT-BR)](docs/screenshots/extension-pt-br.png)

## Download para Windows (Releases)

Baixe na barra lateral direita (**Releases**) do repositório em `https://github.com/Doratiotto07/siphon/releases`:

- **Instalador (`.exe`):** `Siphon-Setup-v1.3.4-windows-x64.exe` (Windows 64 bits — **Intel e AMD**) — permite escolher o **disco e a pasta de instalação**, criar atalhos, ativar **Iniciar com o Windows** e atualizar preservando suas configurações.
- **Portátil (`.zip`):** `Siphon-v1.3.4-windows-x64-portable.zip` (Windows 64 bits — **Intel e AMD**) — extraia e execute `Siphon.exe`.
- **Extensão (`.zip`):** `Siphon-Extension-v1.3.4.zip` — também pode ser baixada e extraída direto de dentro do aplicativo desktop.

> **Importante:** o aplicativo desktop executa o motor local em Go (`127.0.0.1:8787`) silenciosamente em segundo plano na bandeja do Windows e sincroniza idioma (`PT-BR` / `EN`) e configurações com o navegador. **Sem a extensão carregada no navegador, o Siphon não consegue capturar mídias das páginas.**

Para compilar o instalador e os pacotes localmente no Windows:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File ".\scripts\build-release.ps1" -Version "1.3.4"
```

## Recursos

- **Visual Pixel Art 16-bit Laranja:** interface unificada no aplicativo desktop, popup da extensão e botões flutuantes nos sites, com orbe pixelado animado, gráfico de velocidade em tempo real, barras de progresso em lança, painel inspetor com rosácea de vitral de 16 pétalas, categorias clicáveis e controle rápido de banda.
- **Acelerador de Downloads Multi-Conexão (até 16x):** fila persistente com pausa/retomada, limite de banda configurável (`MB/s`), escolha de disco/pasta e organização automática em subpastas (`Videos`, `Audio`, `Playlists`, `Images`, `Files`).
- **Aceleração de Hardware (GPU / CPU):** detecção automática de **NVIDIA (NVENC)**, **Intel (Quick Sync)**, **AMD (AMF)** e **CPU (Intel/AMD)** com fallback seguro.
- **Atualizador Automático (GitHub Releases):** notificação na bandeja do Windows e banner no app quando sai uma nova versão, download verificado por **SHA-256** (`SHA256SUMS.txt`) e modal automático de novidades após atualizar.
- **Execução silenciosa em segundo plano:** bandeja nativa do Windows, opção **Iniciar com o Windows** (minimizado) e zero janelas de CMD piscando.
- **Detecção universal em qualquer site:** captura streams reais (`HLS/M3U8`, `DASH/MPD`, `MP4`, `videoplayback`, players embutidos em iframes e Shadow DOM), com cache inteligente de 10 minutos e **MP4 compatível com WhatsApp**.
- **Botão direto na página (Shadow DOM):** aparece em vídeos, players de áudio, ao lado do sino no YouTube e ao passar o mouse sobre imagens grandes — tudo ativável/desativável por tipo ou por site.
- **Vídeos, Áudio (`kbps`), Playlists (`.zip`) e Imagens originais:** vídeos até `4K/2160p`, áudio em `MP3`, `WAV`, `FLAC`, `M4A` e `OPUS` (`Melhor VBR` a `64 kbps`), playlists completas em `.zip` e imagens em resolução original (`srcset`, upgrade `/originals/` no Pinterest, conversão `PNG`/`JPG`).

## Requisitos (em qualquer PC)

- **Go** `1.24+` (recomendado `1.27+`)
- **yt-dlp** no `PATH`
- **ffmpeg** e **ffprobe** no `PATH`

Instalação rápida no Windows (`winget`):

```cmd
winget install --id "GoLang.Go" -e
winget install --id "yt-dlp.yt-dlp" -e
winget install --id "Gyan.FFmpeg" -e
```

## Como iniciar o backend em qualquer PC

### Opção 1 — Windows CMD (script universal)

Dentro da pasta do projeto (funciona de qualquer diretório, mesmo com espaços no caminho):

```cmd
scripts\start-backend.cmd
```

Ou rodando de fora da pasta do projeto:

```cmd
"C:\caminho\para\siphon\scripts\start-backend.cmd"
```

*(Opcional: passar endereço/porta customizados: `scripts\start-backend.cmd "127.0.0.1:8787"`.)*

### Opção 2 — Windows PowerShell (script universal)

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File ".\scripts\start-backend.ps1"
```

Ou direto se sua política de execução permitir:

```powershell
.\scripts\start-backend.ps1
```

*(Opcional: `-Addr "127.0.0.1:8787"`.)*

### Opção 3 — Linux / macOS (Bash)

```bash
cd "backend" && go run "./cmd/server"
```

### Confirmar se o backend está online

```powershell
# PowerShell
Invoke-RestMethod -Uri "http://127.0.0.1:8787/api/v1/health"
```

```cmd
:: CMD
curl "http://127.0.0.1:8787/api/v1/health"
```

## Como instalar a extensão no navegador (Manifest V3)

1. Abra a página de extensões do seu navegador:
   - **Brave:** `brave://extensions`
   - **Chrome:** `chrome://extensions`
   - **Edge:** `edge://extensions`
   - **Opera:** `opera://extensions`
   - **Vivaldi:** `vivaldi://extensions`
2. Ative o **Modo do desenvolvedor** (*Developer mode*).
3. Clique em **Carregar sem compactação** (*Load unpacked*).
4. Selecione a pasta **`extension`** dentro do repositório clonado.
5. Fixe o ícone **Siphon** na barra de ferramentas do navegador.

## Como baixar mídia

- **Direto na página:** clique no botão **Baixar** no vídeo (ou passe o mouse sobre uma imagem), escolha qualidade/formato/kbps e baixe sem sair da página.
- **Pelo popup:** clique em **Siphon**, clique em **Carregar pagina** (ou cole uma URL) e alterne entre `Videos`, `Audio`, `Playlists` ou `Imagens`.

## Para agentes de IA (Skill + MCP)

Leia [AGENTS.md](AGENTS.md) e a skill bilíngue [skills/siphon-install/SKILL.md](skills/siphon-install/SKILL.md) para instalar dependências, iniciar o backend e guiar o usuário passo a passo na instalação da extensão Manifest V3.

### Servidor MCP (`siphon-mcp`)

O Siphon inclui um servidor **MCP em Go** (zero dependências externas, JSON-RPC 2.0 sobre `stdio`) com 4 ferramentas:

- `siphon_health` — verifica se o backend (`127.0.0.1:8787`), `yt-dlp` e `ffmpeg` estão online.
- `siphon_inspect` — detecta vídeos, áudios, playlists e qualidades disponíveis em uma URL.
- `siphon_download_media` — baixa vídeo, áudio (`MP3`, `WAV`, `FLAC`, `M4A`, `OPUS` + `kbps`) ou playlist (`.zip`) para a pasta Downloads.
- `siphon_download_image` — baixa imagem em alta qualidade (upgrade automático `/originals/` no Pinterest, com conversão opcional para `PNG` ou `JPG`).

Compile o binário:

```powershell
cd "backend"
go build -o "bin\siphon-mcp.exe" "./cmd/mcp"
```

Configuração MCP (Antigravity, Claude Code, Cursor, Codex):

```json
{
  "mcpServers": {
    "siphon": {
      "command": "C:/caminho/para/siphon/backend/bin/siphon-mcp.exe",
      "env": {
        "SIPHON_API_URL": "http://127.0.0.1:8787"
      }
    }
  }
}
```

## Limitação conhecida (DRM)

Sites protegidos por **DRM (Widevine / PlayReady / FairPlay)**, como plataformas fechadas de assinatura de vídeo ou música, não podem ser descriptografados. Nesses casos a extensão informa `DRM nao suportado`.

## Segurança

- O backend escuta apenas em `127.0.0.1:8787`.
- Origens web comuns são bloqueadas via CORS (`403`); apenas `chrome-extension://` e loopback local são aceitos.
- URLs com `file://`, `javascript:`, `data:` ou IPs privados/loopback são bloqueadas (anti-SSRF).
- Nenhum comando é executado via shell (`exec.CommandContext` com slice de argumentos).
- Suporta `LOCAL_TOKEN` opcional para exigir o header `X-Local-Token`.

## Testes, Segurança e CI/CD

Este repositório usa exclusivamente **GitHub Actions** com:

- **`backend-ci`:** `gofmt`, `go vet`, `go test -race`, `go build` e `govulncheck`.
- **`extension-and-assets`:** validação do `manifest.json` (MV3), sintaxe JS, integridade de PNGs (imagens quebradas/corrompidas) e links do README.
- **`anti-malware-and-sast`:** `security-guard.mjs` (comandos destrutivos, droppers, ofuscação JS e segredos), **Gitleaks**, **Semgrep** e **Trivy**.
- **`anti-sabotage-pr-guard`:** bloqueia remoção de arquivos críticos ou exclusão em massa em Pull Requests.
- **`CodeQL`:** análise estática nativa do GitHub para Go e JavaScript.
- **Dependabot:** PRs semanais para atualizar dependências Go e GitHub Actions.
- **Proteção da branch `main`:** exige Pull Request com aprovação do `@Doratiotto07` (`CODEOWNERS`), bloqueia force-push e exclusão da branch.

- **Local:** `cd "backend" && go test -v "./..."`
