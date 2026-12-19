// Command app is the desktop app (M1): drop a video, get English and Burmese subtitles.
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := application.New(application.Options{
		Name:        "ThawBurmeseSub",
		Description: "English and Burmese subtitles for your videos",
		Services:    []application.Service{application.NewService(&Service{})},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "ThawBurmeseSub",
		Width:          760,
		Height:         640,
		MinWidth:       600,
		MinHeight:      560,
		EnableFileDrop: true,
		URL:            "/",
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 44,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(236, 238, 241),
	})

	// The page marks where a video may be dropped; Go gets the paths and hands them back.
	win.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		app.Event.Emit(evFilesDropped, e.Context().DroppedFiles())
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
