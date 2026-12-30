package main

import (
	"embed"
	"log"
	"os"

	"ThothNotes/backend"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	store := backend.NewNotebook(home, os.Getenv("THOTH_HOME"))
	defer store.Close()

	app := application.New(application.Options{
		Name: "Thoth Notes",
		Services: []application.Service{
			application.NewService(backend.NewNotesHandlers(store)),
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: store.ImageMiddleware,
		},
		Mac: application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "Thoth Notes",
		Width: 1120, Height: 768,
		MinWidth: 720, MinHeight: 480,
		BackgroundColour: application.NewRGB(21, 22, 25),
		URL:              "/",
	})
	if err := app.Run(); err != nil {
		log.Print(err)
	}
}
