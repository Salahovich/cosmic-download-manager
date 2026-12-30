// Cosmic is a download manager. This file opens the window and the tray icon;
// the interface lives in frontend, and the engine in internal.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"

	"github.com/Salahovich/cosmic-download-manager/internal/agent"
	"github.com/Salahovich/cosmic-download-manager/internal/app"
	"github.com/Salahovich/cosmic-download-manager/internal/browser"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// id is the name of Cosmic for other programs.
const id = "com.salahovich.cosmic"

//go:embed all:frontend/dist
var assets embed.FS

// The version is only written there, and cmd/release brings the rest up to date.
//
//go:embed frontend/package.json
var details []byte

//go:embed assets/tray.png
var trayIcon []byte

func main() {
	// Unlike the settings, what is in here is not worth a backup.
	cache, err := os.UserCacheDir()
	if err != nil {
		log.Fatal(err)
	}
	folder := filepath.Join(cache, "Cosmic")
	bridge := browser.New(filepath.Join(folder, "browser"), id)
	if browser.StartedByBrowser(os.Args[1:]) {
		if err := bridge.Pass(os.Stdin, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	var project struct{ Version string }
	if err := json.Unmarshal(details, &project); err != nil {
		log.Fatal(err)
	}
	agents := filepath.Join(folder, "agent")
	if name, yes := agent.Started(os.Args[1:]); yes {
		if err := agent.New(agents, name).Run(context.Background(), project.Version); err != nil {
			log.Fatal(err)
		}
		return
	}
	settings, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	program, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	apps := agent.NewApps(agents, program, agent.Here())
	notifier := notifications.New()
	service := app.New(filepath.Join(settings, "Cosmic"), folder, project.Version, notifier, bridge, apps)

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
			UniqueID: id,
			OnSecondInstanceLaunch: func(second application.SecondInstanceData) {
				if slices.Contains(second.Args, app.QuitFlag) {
					application.Get().Quit()
					return
				}
				if !slices.Contains(second.Args, app.HiddenFlag) {
					show()
				}
				app.OpenTorrents(service, second.Args, show)
			},
		},
	})

	// The one that was running has got the message already, and this one was only started for that.
	if slices.Contains(os.Args[1:], app.QuitFlag) {
		return
	}
	if slices.Contains(os.Args[1:], app.UninstallFlag) {
		app.Uninstall(bridge, apps)
		return
	}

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
	cosmic.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		app.ListenToBrowsers(service, show)
		app.ListenToAgents(service, agents)
		app.OpenTorrents(service, os.Args[1:], show)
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
	menu.Add("Quit").OnClick(func(*application.Context) { app.Quit(service) })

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
