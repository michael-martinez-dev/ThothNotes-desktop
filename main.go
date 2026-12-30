package main

import (
	"embed"
	"log"
	"os"

	"ThothNotes/backend"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	store := backend.NewNotebook(home, os.Getenv("THOTH_HOME"))
	defer store.Close()
	handler := backend.NewNotesHandlers(store)

	app := application.New(application.Options{
		Name: "Thoth Notes",
		Icon: appIcon,
		Services: []application.Service{
			application.NewService(handler),
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: store.ImageMiddleware,
		},
		Mac: application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "Thoth Notes",
		EnableFileDrop: true,
		Width:          1120, Height: 768,
		MinWidth: 720, MinHeight: 480,
		BackgroundColour: application.NewRGB(21, 22, 25),
		URL:              "/",
	})
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		target := e.Context().DropTargetDetails()
		if target == nil || target.ElementID != "note-body" || len(e.Context().DroppedFiles()) == 0 {
			return
		}
		token := backend.QueueImageDrop(handler, e.Context().DroppedFiles())
		app.Event.Emit("thoth:image-drop", token)
	})
	if err := app.Run(); err != nil {
		log.Print(err)
	}
}
