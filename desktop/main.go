package main

import (
	"embed"
	"log"
	"os"
	"runtime/debug"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend
var frontendAssets embed.FS

//go:embed embed/Siphon-Extension.zip
var embeddedExtensionZip []byte

func hasBackgroundArg(args []string) bool {
	for _, a := range args {
		if strings.EqualFold(strings.TrimSpace(a), "--background") || strings.EqualFold(strings.TrimSpace(a), "--minimized") {
			return true
		}
	}
	return false
}

func tuneDesktopMemory() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(25)
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(32 << 20)
	}
	if os.Getenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS") == "" {
		_ = os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", strings.Join([]string{
			"--disable-extensions",
			"--disable-sync",
			"--disable-background-networking",
			"--disable-default-apps",
			"--disable-component-update",
			"--disable-features=Translate,BackForwardCache,MediaRouter,OptimizationHints,msSmartScreenProtection",
			"--renderer-process-limit=1",
			"--js-flags=--max-old-space-size=48",
		}, " "))
	}
}

func main() {
	tuneDesktopMemory()

	releaseMutex, alreadyRunning := acquireSingleInstance()
	if alreadyRunning {
		signalExistingInstance()
		return
	}
	defer releaseMutex()

	app := NewApp(embeddedExtensionZip)
	startHidden := hasBackgroundArg(getOSArgs()) && app.shouldStartMinimized()
	app.setInitiallyHidden(startHidden)

	err := wails.Run(&options.App{
		Title:            "Siphon",
		Width:            1180,
		Height:           740,
		MinWidth:         940,
		MinHeight:        620,
		Frameless:        true,
		StartHidden:      startHidden,
		AssetServer:      &assetserver.Options{Assets: frontendAssets},
		BackgroundColour: &options.RGBA{R: 15, G: 12, B: 16, A: 1},
		OnStartup:        app.startup,
		OnBeforeClose:    app.beforeClose,
		OnShutdown:       app.shutdown,
		Bind: []any{
			app,
		},
		Windows: &windows.Options{
			Theme:                windows.Dark,
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
			WebviewGpuIsDisabled: true,
		},
	})
	if err != nil {
		log.Fatalf("failed to start Siphon Desktop: %v", err)
	}
}
