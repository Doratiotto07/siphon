---
name: siphon-install
description: >
  Instala dependências, inicia o backend local em Go, verifica o health check em
  `http://127.0.0.1:8787/api/v1/health` e orienta o usuário passo a passo (em
  Português ou Inglês) a instalar a extensão Siphon compatível com Manifest V3
  (Brave, Chrome, Edge, Opera ou Vivaldi). Acionar sempre que o usuário pedir
  para instalar, configurar, ativar, iniciar o Siphon ou carregar a extensão no
  navegador. Triggers: "instala o Siphon", "ativa o backend do Siphon", "como
  instalo a extensão no navegador", "install Siphon", "start Siphon backend",
  "load Manifest V3 extension", "setup siphon", "rodar o Siphon no meu PC".
  NÃO use para modificar regras de CI/CD do GitHub Actions, criar VMs na nuvem
  ou desenvolver novos recursos no código do backend/extensão.
---

# Siphon Install & Setup (PT-BR / English)

Guia operacional bilíngue para agentes de IA instalarem dependências, iniciarem o backend local em Go do **Siphon**, validarem o endpoint de saúde e orientarem o usuário a carregar a extensão **Manifest V3** em qualquer navegador Chromium compatível (**Brave, Chrome, Edge, Opera ou Vivaldi**).

**Regra de idioma:** responda no mesmo idioma do usuário (Português ou English).
**Regra de aspas:** envolva sempre caminhos, variáveis e argumentos entre aspas em comandos CMD, PowerShell e Bash.

## Workflow (PT-BR)

1. Localizar a pasta raiz do repositório clonado (`extension\manifest.json`, `backend\go.mod`, `scripts\start-backend.cmd`).
   - **SE** o repositório ainda não estiver clonado → clonar com `git clone "https://github.com/Doratiotto07/siphon.git"`.
2. Verificar as 3 dependências obrigatórias no `PATH`:
   - Windows (PowerShell): `foreach ($c in @("go", "yt-dlp", "ffmpeg")) { Get-Command "$c" -ErrorAction SilentlyContinue | Select-Object Name,Source }`
   - Windows (CMD): `where "go" & where "yt-dlp" & where "ffmpeg"`
   - Linux/macOS: `command -v "go" "yt-dlp" "ffmpeg"`
3. **SE** alguma dependência estiver ausente → informar exatamente qual falta e fornecer (ou executar, se autorizado) o comando de instalação:
   - **Windows (`winget`):**
     - `winget install --id "GoLang.Go" -e`
     - `winget install --id "yt-dlp.yt-dlp" -e`
     - `winget install --id "Gyan.FFmpeg" -e`
   - **macOS (`brew`):** `brew install "go" "yt-dlp" "ffmpeg"`
   - **Linux (Debian/Ubuntu):** `sudo apt-get update && sudo apt-get install -y "golang-go" "ffmpeg" "yt-dlp"`
   - Após instalar no Windows, orientar a **fechar e reabrir o terminal** para atualizar o `PATH`.
4. Iniciar o backend local em `127.0.0.1:8787`:
   - **Windows CMD (universal):** `"<REPO_ROOT>\scripts\start-backend.cmd"`
   - **Windows PowerShell (universal):** `powershell -NoProfile -ExecutionPolicy Bypass -File "<REPO_ROOT>\scripts\start-backend.ps1"`
   - **Linux / macOS:** `cd "<REPO_ROOT>/backend" && go run "./cmd/server"`
5. Confirmar que o servidor está online:
   - PowerShell: `Invoke-RestMethod -Uri "http://127.0.0.1:8787/api/v1/health"`
   - CMD / Bash: `curl "http://127.0.0.1:8787/api/v1/health"`
   - Confirmar `"status": "ok"`, `"ytdlp": true` e `"ffmpeg": true`.
6. Orientar o usuário (passo a passo claro) a instalar a extensão no navegador compatível com **Manifest V3**:
   - **Brave:** abrir `brave://extensions`
   - **Chrome:** abrir `chrome://extensions`
   - **Edge:** abrir `edge://extensions`
   - **Opera:** abrir `opera://extensions`
   - **Vivaldi:** abrir `vivaldi://extensions`
   - Ativar **Modo do desenvolvedor** (*Developer mode*).
   - Clicar em **Carregar sem compactação** (*Load unpacked*).
   - Selecionar a pasta **`<REPO_ROOT>\extension`** (que contém `manifest.json`).
   - Fixar o ícone **Siphon** na barra do navegador e clicar nele (deve aparecer **`Online`** em verde).

## Workflow (English)

1. Locate the cloned repository root (`extension/manifest.json`, `backend/go.mod`, `scripts/start-backend.cmd`).
   - **IF** not cloned yet → run `git clone "https://github.com/Doratiotto07/siphon.git"`.
2. Check required tools on `PATH`: `go`, `yt-dlp`, and `ffmpeg`.
3. **IF** any tool is missing → list the missing tool(s) and install (or instruct the user):
   - **Windows (`winget`):** `winget install --id "GoLang.Go" -e`, `winget install --id "yt-dlp.yt-dlp" -e`, `winget install --id "Gyan.FFmpeg" -e` (restart terminal afterwards).
   - **macOS (`brew`):** `brew install "go" "yt-dlp" "ffmpeg"`.
   - **Linux (Debian/Ubuntu):** `sudo apt-get update && sudo apt-get install -y "golang-go" "ffmpeg" "yt-dlp"`.
4. Start the local Go backend on `127.0.0.1:8787`:
   - **Windows CMD (universal):** `"<REPO_ROOT>\scripts\start-backend.cmd"`
   - **Windows PowerShell (universal):** `powershell -NoProfile -ExecutionPolicy Bypass -File "<REPO_ROOT>\scripts\start-backend.ps1"`
   - **Linux / macOS:** `cd "<REPO_ROOT>/backend" && go run "./cmd/server"`
5. Verify health at `"http://127.0.0.1:8787/api/v1/health"` (`"status": "ok"`, `"ytdlp": true`, `"ffmpeg": true`).
6. Guide the user to load the **Manifest V3** extension in their browser:
   - Open `brave://extensions`, `chrome://extensions`, `edge://extensions`, `opera://extensions`, or `vivaldi://extensions`.
   - Enable **Developer mode**.
   - Click **Load unpacked**.
   - Select **`<REPO_ROOT>/extension`** (the folder containing `manifest.json`).
   - Pin **Siphon** to the toolbar and verify the badge shows **`Online`**.

## Output Format

Entregar sempre:
1. **Status das dependências** (`go`, `yt-dlp`, `ffmpeg` — encontradas ou comando para instalar).
2. **Comando exato para iniciar o backend** (CMD, PowerShell ou Bash, tudo entre aspas).
3. **Resultado do health check** (`http://127.0.0.1:8787/api/v1/health`).
4. **Checklist curto de instalação no navegador** compatível com Manifest V3 (incluindo o caminho exato da pasta `extension/`).

## Edge Cases

- **Firefox / Safari:** não suportam carregamento direto de `chrome://extensions` sem conversão/assinatura; explicar honestamente que o Siphon foi construído para navegadores Chromium com **Manifest V3** (Brave, Chrome, Edge, Opera, Vivaldi).
- **Porta `8787` já em uso:** passar outra porta (`scripts\start-backend.cmd "127.0.0.1:8788"` ou `-Addr "127.0.0.1:8788"`) e avisar que a extensão usa `127.0.0.1:8787` por padrão.
- **`server.exe` desatualizado após `git pull`:** apagar `backend\bin\server.exe` e rodar `scripts\start-backend.cmd` (ou `.ps1`) novamente para recompilar.
- **Health check retorna `ytdlp: false` ou `ffmpeg: false`:** orientar a instalar a dependência faltante e reabrir o terminal antes de reiniciar o backend.
- **Popup mostra `Offline`:** confirmar se o terminal do backend continua aberto (não fechar a janela enquanto usar a extensão) e validar `http://127.0.0.1:8787/api/v1/health`.
- **Site com DRM (Netflix, Prime Video, Spotify DRM):** informar honestamente que conteúdo protegido por DRM não pode ser baixado.
- **Uso por agentes via MCP:** compilar `cd "backend" && go build -o "bin\siphon-mcp.exe" "./cmd/mcp"` e registrar o servidor `stdio` (`siphon_health`, `siphon_inspect`, `siphon_download_media`, `siphon_download_image`) com `SIPHON_API_URL="http://127.0.0.1:8787"`.

## Examples

### Exemplo 1 (PT-BR — Windows CMD)
Input: "Acabei de baixar o Siphon no Windows, como ativo o backend no CMD e instalo no Brave?"
Output:
- Checar `go`, `yt-dlp` e `ffmpeg` com `where`.
- Iniciar backend: `"<CAMINHO_DO_REPO>\scripts\start-backend.cmd"`
- Validar: `curl "http://127.0.0.1:8787/api/v1/health"` (`"status": "ok"`).
- No Brave: abrir `brave://extensions` → ativar **Modo do desenvolvedor** → **Carregar sem compactação** → selecionar `"<CAMINHO_DO_REPO>\extension"` → confirmar badge **Online**.

### Exemplo 2 (English — Chrome / PowerShell)
Input: "Help me install and start Siphon on Windows PowerShell and load it in Chrome."
Output:
- Check `go`, `yt-dlp`, and `ffmpeg` (install via `winget` if missing and reopen terminal).
- Start backend: `powershell -NoProfile -ExecutionPolicy Bypass -File "<REPO_ROOT>\scripts\start-backend.ps1"`
- Verify: `Invoke-RestMethod -Uri "http://127.0.0.1:8787/api/v1/health"`.
- In Chrome: open `chrome://extensions` → enable **Developer mode** → **Load unpacked** → pick `"<REPO_ROOT>\extension"` → pin **Siphon** and confirm **`Online`**.
