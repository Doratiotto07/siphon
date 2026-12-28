# VideoGrab (Extensão Brave + Backend Go)

Extensão **Manifest V3** para o **Brave** integrada a um backend local em **Go** (`127.0.0.1:8787`) que carrega a página atual ou qualquer URL, identifica vídeos com miniatura e baixa na **melhor qualidade disponível** (via `yt-dlp` + `ffmpeg`).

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
3. Clique em **Carregar sem compactação** e selecione a pasta `d:\agentes\Sites\brave-video-downloader\extension`.
4. Fixe o ícone **VideoGrab** na barra do Brave.

### 3. Baixar um vídeo

1. Abra a página com o vídeo (ou cole a URL no campo **Pagina ou link do video**).
2. Clique em **Carregar pagina**.
3. O card aparece com a **miniatura**, resolução máxima detectada e duração.
4. Clique em **Baixar melhor qualidade** e acompanhe o progresso até o arquivo ir para a pasta de **Downloads** do Brave.

## Limitação conhecida (DRM)

Sites protegidos por **DRM (Widevine / PlayReady / FairPlay)**, como serviços de assinatura fechados, não podem ser descriptografados. Nesses casos a extensão exibe o aviso `DRM nao suportado`.

## Segurança

- O backend escuta apenas em `127.0.0.1:8787`.
- Origens web comuns são bloqueadas via CORS (`403`); apenas `chrome-extension://` e loopback local são aceitos.
- URLs com `file://`, `javascript:`, `data:` ou IPs privados/loopback são bloqueadas.
- Suporta `LOCAL_TOKEN` opcional para exigir o header `X-Local-Token`.

## Testes e CI/CD

- Local (backend): `cd "backend" && go test -v "./..."`
- CI/CD na VM do Guara.run (sem GitHub Actions): `.\scripts\run-ci-in-vm.ps1 -NoPush`
