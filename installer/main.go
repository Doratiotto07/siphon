package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend
var frontendAssets embed.FS

//go:embed all:payload
var payloadFS embed.FS

func main() {
	inst := NewInstaller(payloadFS)

	err := wails.Run(&options.App{
		Title:     "Siphon Setup",
		Width:     800,
		Height:    600,
		MinWidth:  700,
		MinHeight: 540,
		Frameless: true,
		AssetServer: &assetserver.Options{
			Assets: frontendAssets,
		},
		BackgroundColour: &options.RGBA{R: 9, G: 10, B: 13, A: 1},
		OnStartup:        inst.startup,
		Bind: []any{
			inst,
		},
		Windows: &windows.Options{
			Theme:                windows.Dark,
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
		},
	})
	if err != nil {
		log.Fatalf("failed to start Siphon Setup: %v", err)
	}
}
