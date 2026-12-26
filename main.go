package main

import (
	"embed"
	"log"

	"github.com/brein/awstool/internal/ddb"
	"github.com/brein/awstool/internal/httpdev"
	"github.com/brein/awstool/internal/itemedit"
	"github.com/brein/awstool/internal/mysqlsvc"
	"github.com/brein/awstool/internal/profile"
	"github.com/brein/awstool/internal/redissvc"
	"github.com/brein/awstool/internal/s3svc"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Wails uses Go's `embed` package to embed the frontend files into the binary.
// Any files in the frontend/dist folder will be embedded into the binary and
// made available to the frontend.
//
//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Register typed events so the binding generator produces strongly typed
	// JS/TS APIs for them.
	application.RegisterEvent[s3svc.ProgressEvent]("s3:progress")
	application.RegisterEvent[ddb.BatchProgress]("ddb:batch")
}

func main() {
	store, err := profile.NewStore()
	if err != nil {
		log.Fatal(err)
	}

	var transport application.Transport
	if addr := httpdev.Addr(); addr != "" {
		// Dev/CI: expose assets + IPC over real HTTP for browser-based testing.
		transport = httpdev.NewTransport(addr)
	}

	mysqlService := mysqlsvc.NewService(store)
	defer mysqlService.Close()

	app := application.New(application.Options{
		Name:        "anyclient",
		Description: "S3 / DynamoDB / Redis / MySQL & Aurora visual tool for local and cloud services",
		Transport:   transport,
		Services: []application.Service{
			application.NewService(profile.NewService(store)),
			application.NewService(ddb.NewService(store)),
			application.NewService(s3svc.NewService(store)),
			application.NewService(redissvc.NewService(store)),
			application.NewService(mysqlService),
			application.NewService(&itemedit.Service{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "anyclient",
		Width:            1280,
		Height:           820,
		// The UI is light by default; paint the same colour before the webview
		// has its first frame so the window does not flash dark on launch.
		BackgroundColour: application.NewRGB(255, 255, 255),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
