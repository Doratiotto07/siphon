package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
)

const (
	ProtocolVersion = "2024-11-05"
	ServerName      = "siphon-mcp"
	ServerVersion   = "1.0.0"
)

type RPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type RPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type ToolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type ToolResult struct {
	Content []ToolContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

type ToolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type Server struct {
	apiBase    string
	localToken string
	defaultDir string
	httpClient *http.Client
}

func NewServer(apiBase, localToken, defaultDir string) *Server {
	base := strings.TrimRight(strings.TrimSpace(apiBase), "/")
	if base == "" {
		base = "http://127.0.0.1:8787"
	}
	if strings.TrimSpace(defaultDir) == "" {
		if home, err := os.UserHomeDir(); err == nil {
			defaultDir = filepath.Join(home, "Downloads")
		} else {
			defaultDir = "."
		}
	}
	return &Server{
		apiBase:    base,
		localToken: localToken,
		defaultDir: defaultDir,
		httpClient: &http.Client{Timeout: 60 * time.Second},
	}
}

func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var req RPCRequest
		if err := json.Unmarshal(line, &req); err != nil {
			_ = enc.Encode(RPCResponse{
				JSONRPC: "2.0",
				Error:   &RPCError{Code: -32700, Message: "parse error"},
			})
			continue
		}
		if len(req.ID) == 0 {
			// JSON-RPC notification (e.g., notifications/initialized): no response expected.
			continue
		}
		resp := s.HandleRequest(ctx, req)
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func (s *Server) HandleRequest(ctx context.Context, req RPCRequest) RPCResponse {
	switch req.Method {
	case "initialize":
		return RPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": ProtocolVersion,
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    ServerName,
					"version": ServerVersion,
				},
			},
		}
	case "ping":
		return RPCResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		return RPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": ToolDefinitions(),
			},
		}
	case "tools/call":
		var params ToolCallParams
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return RPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &RPCError{Code: -32602, Message: "invalid params"},
			}
		}
		result := s.callTool(ctx, params.Name, params.Arguments)
		return RPCResponse{JSONRPC: "2.0", ID: req.ID, Result: result}
	default:
		return RPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &RPCError{Code: -32601, Message: "method not found: " + req.Method},
		}
	}
}

func ToolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "siphon_health",
			"description": "Verifica se o backend local do Siphon (127.0.0.1:8787) esta online e se yt-dlp e ffmpeg estao disponiveis.",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "siphon_inspect",
			"description": "Inspeciona uma URL e retorna videos, audios, playlists e opcoes de qualidade disponiveis pelo Siphon.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url": map[string]any{
						"type":        "string",
						"description": "URL publica http/https da pagina, video, audio ou playlist.",
					},
					"include_playlist": map[string]any{
						"type":        "boolean",
						"description": "Quando true, detecta a playlist inteira (ate 50 itens).",
					},
				},
				"required": []string{"url"},
			},
		},
		{
			"name":        "siphon_download_media",
			"description": "Baixa video, audio (MP3, WAV, FLAC, M4A, OPUS com escolha de kbps) ou playlist completa (.zip) via backend do Siphon e salva no disco.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"video_id": map[string]any{
						"type":        "string",
						"description": "ID retornado por siphon_inspect (opcional se url for informada).",
					},
					"url": map[string]any{
						"type":        "string",
						"description": "URL da pagina/midia caso video_id nao seja informado.",
					},
					"quality": map[string]any{
						"type":        "string",
						"description": "best, 2160, 1440, 1080, 720, 480, 360, audio-mp3, audio-wav, audio-flac, audio-m4a ou audio-opus.",
					},
					"audio_bitrate": map[string]any{
						"type":        "string",
						"description": "Taxa de bits para MP3/M4A/OPUS: 0 (melhor VBR), 320, 256, 192, 128, 96 ou 64.",
					},
					"include_playlist": map[string]any{
						"type":        "boolean",
						"description": "Quando true e usando url, baixa a playlist inteira em .zip.",
					},
					"output_dir": map[string]any{
						"type":        "string",
						"description": "Pasta de destino (padrao: pasta Downloads do usuario).",
					},
				},
			},
		},
		{
			"name":        "siphon_download_image",
			"description": "Baixa uma imagem em alta qualidade (upgrade automatico para /originals/ no Pinterest) com conversao opcional para PNG ou JPG.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url": map[string]any{
						"type":        "string",
						"description": "URL publica http/https da imagem.",
					},
					"title": map[string]any{
						"type":        "string",
						"description": "Nome base opcional do arquivo.",
					},
					"format": map[string]any{
						"type":        "string",
						"description": "original (padrao), png ou jpg.",
					},
					"output_dir": map[string]any{
						"type":        "string",
						"description": "Pasta de destino (padrao: pasta Downloads do usuario).",
					},
				},
				"required": []string{"url"},
			},
		},
	}
}

func (s *Server) callTool(ctx context.Context, name string, rawArgs json.RawMessage) ToolResult {
	switch name {
	case "siphon_health":
		data, err := s.doJSON(ctx, http.MethodGet, "/api/v1/health", nil)
		if err != nil {
			return errResult(fmt.Sprintf("Backend Siphon offline em %s: %v", s.apiBase, err))
		}
		return okJSON(data)

	case "siphon_inspect":
		var args struct {
			URL             string `json:"url"`
			IncludePlaylist bool   `json:"include_playlist"`
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil || strings.TrimSpace(args.URL) == "" {
			return errResult("Parametro 'url' obrigatorio.")
		}
		data, err := s.doJSON(ctx, http.MethodPost, "/api/v1/inspect", map[string]any{
			"page_url":         strings.TrimSpace(args.URL),
			"include_playlist": args.IncludePlaylist,
		})
		if err != nil {
			return errResult(err.Error())
		}
		return okJSON(data)

	case "siphon_download_media":
		return s.handleDownloadMedia(ctx, rawArgs)

	case "siphon_download_image":
		return s.handleDownloadImage(ctx, rawArgs)

	default:
		return errResult("Ferramenta desconhecida: " + name)
	}
}

func (s *Server) handleDownloadMedia(ctx context.Context, rawArgs json.RawMessage) ToolResult {
	var args struct {
		VideoID         string `json:"video_id"`
		URL             string `json:"url"`
		Quality         string `json:"quality"`
		AudioBitrate    string `json:"audio_bitrate"`
		IncludePlaylist bool   `json:"include_playlist"`
		OutputDir       string `json:"output_dir"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return errResult("Argumentos invalidos.")
	}

	videoID := strings.TrimSpace(args.VideoID)
	if videoID == "" {
		if strings.TrimSpace(args.URL) == "" {
			return errResult("Informe 'video_id' ou 'url'.")
		}
		insp, err := s.doJSON(ctx, http.MethodPost, "/api/v1/inspect", map[string]any{
			"page_url":         strings.TrimSpace(args.URL),
			"include_playlist": args.IncludePlaylist,
		})
		if err != nil {
			return errResult("Falha ao inspecionar URL: " + err.Error())
		}
		videos, _ := insp["videos"].([]any)
		if len(videos) == 0 {
			return errResult("Nenhuma midia encontrada na URL informada.")
		}
		first, _ := videos[0].(map[string]any)
		videoID, _ = first["id"].(string)
		if drm, _ := first["drm_protected"].(bool); drm {
			return errResult("Midia protegida por DRM; nao e possivel baixar.")
		}
		if videoID == "" {
			return errResult("ID da midia nao retornado pelo backend.")
		}
	}

	job, err := s.doJSON(ctx, http.MethodPost, "/api/v1/downloads", map[string]any{
		"video_id":      videoID,
		"quality":       defaultStr(args.Quality, "best"),
		"audio_bitrate": defaultStr(args.AudioBitrate, "0"),
	})
	if err != nil {
		return errResult("Falha ao iniciar download: " + err.Error())
	}
	jobID, _ := job["id"].(string)
	if jobID == "" {
		return errResult("Backend nao retornou job id.")
	}

	// Poll until terminal state (up to 30 minutes for large playlists).
	deadline := time.Now().Add(30 * time.Minute)
	var final map[string]any
	for {
		if time.Now().After(deadline) {
			return errResult("Tempo limite aguardando download " + jobID)
		}
		snap, err := s.doJSON(ctx, http.MethodGet, "/api/v1/downloads/"+jobID, nil)
		if err != nil {
			return errResult("Erro consultando status: " + err.Error())
		}
		stage, _ := snap["stage"].(string)
		if stage == "ready" {
			final = snap
			break
		}
		if stage == "error" || stage == "cancelled" {
			msg, _ := snap["error"].(string)
			return errResult(fmt.Sprintf("Download terminou com '%s': %s", stage, msg))
		}
		select {
		case <-ctx.Done():
			return errResult("Operacao cancelada.")
		case <-time.After(1 * time.Second):
		}
	}

	fileURL, _ := final["file_url"].(string)
	filename, _ := final["filename"].(string)
	savedPath, size, err := s.saveRemoteFile(ctx, fileURL, args.OutputDir, defaultStr(filename, "media.mp4"))
	if err != nil {
		return errResult("Falha ao salvar arquivo: " + err.Error())
	}
	return okJSON(map[string]any{
		"status":     "saved",
		"saved_path": savedPath,
		"size_bytes": size,
		"filename":   filepath.Base(savedPath),
		"quality":    defaultStr(args.Quality, "best"),
	})
}

func (s *Server) handleDownloadImage(ctx context.Context, rawArgs json.RawMessage) ToolResult {
	var args struct {
		URL       string `json:"url"`
		Title     string `json:"title"`
		Format    string `json:"format"`
		OutputDir string `json:"output_dir"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil || strings.TrimSpace(args.URL) == "" {
		return errResult("Parametro 'url' obrigatorio.")
	}
	primary := strings.TrimSpace(args.URL)
	fallback := ""
	if upgraded := UpgradePinterestURL(primary); upgraded != "" {
		fallback = primary
		primary = upgraded
	}
	item, err := s.doJSON(ctx, http.MethodPost, "/api/v1/images/prepare", map[string]any{
		"url":          primary,
		"fallback_url": fallback,
		"title":        strings.TrimSpace(args.Title),
		"format":       defaultStr(args.Format, "original"),
	})
	if err != nil {
		return errResult("Falha ao preparar imagem: " + err.Error())
	}
	fileURL, _ := item["file_url"].(string)
	filename, _ := item["filename"].(string)
	savedPath, size, err := s.saveRemoteFile(ctx, fileURL, args.OutputDir, defaultStr(filename, "imagem.jpg"))
	if err != nil {
		return errResult("Falha ao salvar imagem: " + err.Error())
	}
	return okJSON(map[string]any{
		"status":     "saved",
		"saved_path": savedPath,
		"size_bytes": size,
		"filename":   filepath.Base(savedPath),
		"source_url": item["source_url"],
	})
}

func UpgradePinterestURL(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	if !strings.EqualFold(parsed.Hostname(), "i.pinimg.com") || strings.Contains(parsed.Path, "/originals/") {
		return ""
	}
	for _, seg := range []string{"/236x/", "/474x/", "/564x/", "/736x/", "/1200x/"} {
		if strings.Contains(parsed.Path, seg) {
			parsed.Path = strings.Replace(parsed.Path, seg, "/originals/", 1)
			parsed.RawPath = ""
			return parsed.String()
		}
	}
	return ""
}

func (s *Server) doJSON(ctx context.Context, method, path string, body any) (map[string]any, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.apiBase+path, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if s.localToken != "" {
		req.Header.Set("X-Local-Token", s.localToken)
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("resposta invalida (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		if msg, ok := parsed["error"].(string); ok && msg != "" {
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
		}
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return parsed, nil
}

const maxMCPDownloadBytes = 4 << 30 // 4 GiB

var allowedMCPFilePathRe = regexp.MustCompile(`^/api/v1/(downloads|images)/[A-Za-z0-9_-]{1,64}/file$`)

func (s *Server) saveRemoteFile(ctx context.Context, path, outputDir, filename string) (string, int64, error) {
	if !allowedMCPFilePathRe.MatchString(strings.TrimSpace(path)) {
		return "", 0, fmt.Errorf("caminho de arquivo remoto invalido")
	}
	dir := strings.TrimSpace(outputDir)
	if dir == "" {
		dir = s.defaultDir
	}
	if security.IsUNCOrDevicePath(dir) {
		return "", 0, fmt.Errorf("diretorio de destino UNC ou de dispositivo nao permitido")
	}
	if err := security.EnsurePrivateDir(dir); err != nil {
		return "", 0, err
	}
	safeName := filepath.Base(strings.TrimSpace(filename))
	if safeName == "" || safeName == "." || safeName == ".." || safeName == string(filepath.Separator) {
		safeName = "download.bin"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.apiBase+path, nil)
	if err != nil {
		return "", 0, err
	}
	if s.localToken != "" {
		req.Header.Set("X-Local-Token", s.localToken)
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", 0, fmt.Errorf("HTTP %d ao baixar arquivo", resp.StatusCode)
	}
	if resp.ContentLength > maxMCPDownloadBytes {
		return "", 0, fmt.Errorf("arquivo excede o limite maximo permitido")
	}

	out, destPath, err := createUniqueFileExclusive(dir, safeName)
	if err != nil {
		return "", 0, err
	}
	limited := io.LimitReader(resp.Body, maxMCPDownloadBytes+1)
	n, copyErr := io.Copy(out, limited)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(destPath)
		return "", 0, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(destPath)
		return "", 0, closeErr
	}
	if n > maxMCPDownloadBytes {
		_ = os.Remove(destPath)
		return "", 0, fmt.Errorf("arquivo excede o limite maximo permitido")
	}
	return destPath, n, nil
}

func createUniqueFileExclusive(dir, filename string) (*os.File, string, error) {
	base := filepath.Base(filename)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 0; i < 1000; i++ {
		name := base
		if i > 0 {
			name = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		candidate := filepath.Join(dir, name)
		f, err := os.OpenFile(candidate, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			return f, candidate, nil
		}
		if !os.IsExist(err) {
			return nil, "", err
		}
	}
	return nil, "", fmt.Errorf("nao foi possivel reservar nome unico de arquivo em %s", dir)
}

func okJSON(data any) ToolResult {
	b, _ := json.MarshalIndent(data, "", "  ")
	return ToolResult{
		Content: []ToolContent{{Type: "text", Text: string(b)}},
	}
}

func errResult(msg string) ToolResult {
	return ToolResult{
		IsError: true,
		Content: []ToolContent{{Type: "text", Text: msg}},
	}
}

func defaultStr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return strings.TrimSpace(v)
}
