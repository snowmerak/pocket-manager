package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

const appName = "Pocket Manager"

func main() {
	application.RegisterEvent[TiinyChatDelta](chatDeltaEvent)
	var app *application.App
	service := &TiinyService{
		http:     newTiinyHTTPClient(),
		emitChat: func(delta TiinyChatDelta) { app.Event.Emit(chatDeltaEvent, delta) },
	}
	app = application.New(application.Options{
		Name:        appName,
		Description: appName + " desktop app",
		Services:    []application.Service{application.NewService(service)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets), Middleware: service.mediaAssets},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		OnShutdown:  service.closeSession,
	})

	service.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            appName,
		Width:            1120,
		Height:           740,
		MinWidth:         540,
		MinHeight:        540,
		BackgroundColour: application.NewRGB(245, 247, 251),
		URL:              "/",
	})
	configureBackgroundWindow(app, service.window)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
