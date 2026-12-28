package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitializeAndToolsList(t *testing.T) {
	srv := NewServer("http://127.0.0.1:8787", "", t.TempDir())

	initResp := srv.HandleRequest(context.Background(), RPCRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`1`),
		Method:  "initialize",
	})
	if initResp.Error != nil {
		t.Fatalf("unexpected error: %+v", initResp.Error)
	}

	listResp := srv.HandleRequest(context.Background(), RPCRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`2`),
		Method:  "tools/list",
	})
	if listResp.Error != nil {
		t.Fatalf("unexpected error: %+v", listResp.Error)
	}
	b, _ := json.Marshal(listResp.Result)
	for _, name := range []string{"siphon_health", "siphon_inspect", "siphon_download_media", "siphon_download_image"} {
		if !strings.Contains(string(b), name) {
			t.Fatalf("expected tool %q in tools/list", name)
		}
	}
}

func TestUpgradePinterestURL(t *testing.T) {
	in := "https://i.pinimg.com/736x/aa/bb/cc/abc.jpg"
	want := "https://i.pinimg.com/originals/aa/bb/cc/abc.jpg"
	if got := UpgradePinterestURL(in); got != want {
		t.Fatalf("UpgradePinterestURL(%q) = %q, want %q", in, got, want)
	}
	if got := UpgradePinterestURL(want); got != "" {
		t.Fatalf("expected empty for already-original URL, got %q", got)
	}
}

func TestDownloadImageToolEndToEnd(t *testing.T) {
	fakeAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/images/prepare":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"img1","filename":"pin.jpg","file_url":"/api/v1/images/img1/file","source_url":"https://i.pinimg.com/originals/a.jpg"}`))
		case "/api/v1/images/img1/file":
			_, _ = w.Write([]byte("fake-jpeg-bytes"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer fakeAPI.Close()

	outDir := t.TempDir()
	srv := NewServer(fakeAPI.URL, "", outDir)
	args, _ := json.Marshal(map[string]any{
		"url":        "https://i.pinimg.com/736x/a.jpg",
		"output_dir": outDir,
	})
	params, _ := json.Marshal(map[string]any{
		"name":      "siphon_download_image",
		"arguments": json.RawMessage(args),
	})
	resp := srv.HandleRequest(context.Background(), RPCRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`3`),
		Method:  "tools/call",
		Params:  params,
	})
	res, ok := resp.Result.(ToolResult)
	if !ok || res.IsError {
		t.Fatalf("expected success ToolResult, got %+v", resp.Result)
	}
	data, err := os.ReadFile(filepath.Join(outDir, "pin.jpg"))
	if err != nil || string(data) != "fake-jpeg-bytes" {
		t.Fatalf("unexpected saved file: err=%v data=%q", err, string(data))
	}
}
