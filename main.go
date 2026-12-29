// Cosmic is a download manager. This file opens the window and the tray icon;
// the interface lives in frontend, and the engine in internal.
package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"
	"slices"

	"github.com/Salahovich/cosmic-download-manager/internal/app"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed assets/tray.png
var trayIcon []byte

func main() {
	settings, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	// Unlike the settings, the video tools are not worth a backup.
	cache, err := os.UserCacheDir()
	if err != nil {
		log.Fatal(err)
	}
	notifier := notifications.New()
	service := app.New(filepath.Join(settings, "Cosmic"), filepath.Join(cache, "Cosmic", "tools"), notifier)

	var window *application.WebviewWindow
	show := func() {
		if window == nil {
			return
		}
		app.Shown(service)
		window.Show()
		window.UnMinimise()
		window.Focus()
	}

	cosmic := application.New(application.Options{
		Name:        "Cosmic",
		Description: "Download manager",
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Services: []application.Service{application.NewService(notifier), application.NewService(service)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.salahovich.cosmic",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				show()
			},
		},
	})

	hidden := slices.Contains(os.Args[1:], app.HiddenFlag)
	if hidden {
		app.Hidden(service)
	}
	window = cosmic.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Cosmic",
		Width:            1120,
		Height:           740,
		MinWidth:         760,
		MinHeight:        480,
		Frameless:        true,
		BackgroundColour: application.NewRGB(10, 10, 10),
		URL:              "/",
		Hidden:           hidden,
	})
	notifier.OnNotificationResponse(func(notifications.NotificationResult) { show() })

	// Closing the window keeps downloads running; Quit in the tray menu ends them.
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		window.Hide()
		app.Hidden(service)
		event.Cancel()
	})

	menu := cosmic.NewMenu()
	menu.Add("Open Cosmic").OnClick(func(*application.Context) { show() })
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { cosmic.Quit() })

	tray := cosmic.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip("Cosmic")
	tray.SetMenu(menu)
	tray.OnClick(show)

	if err := cosmic.Run(); err != nil {
		alert("Cosmic could not start.\n\n" + err.Error())
		log.Fatal(err)
	}
}
