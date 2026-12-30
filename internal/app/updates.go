package app

import (
	"log"

	"github.com/Salahovich/cosmic-download-manager/internal/agent"
	"github.com/Salahovich/cosmic-download-manager/internal/assoc"
	"github.com/Salahovich/cosmic-download-manager/internal/browser"
	"github.com/Salahovich/cosmic-download-manager/internal/update"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

const (
	// QuitFlag ends the Cosmic that is running. The installer needs its file.
	QuitFlag = "--quit"
	// UninstallFlag takes back what Cosmic has written into Windows for other programs.
	UninstallFlag = "--uninstall"
)

func (s *Service) updated(status update.Status) {
	application.Get().Event.Emit("update", status)
	if !status.Ready || status.Version == s.announced.Load() {
		return
	}
	s.announced.Store(status.Version)
	if s.hidden.Load() {
		s.notify(notifications.NotificationOptions{ID: "update", Title: s.say("Cosmic " + status.Version + " is ready"), Body: s.say("It is installed when you quit Cosmic.")})
	}
}

func (s *Service) Updates() update.Status { return s.updater.Status() }

// LookForUpdate also downloads what it finds. The status says how that goes.
func (s *Service) LookForUpdate() {
	go func() {
		if err := s.updater.Look(s.updates); err != nil {
			log.Println("could not get an update:", err)
		}
	}()
}

// InstallUpdate closes Cosmic and opens the new one.
func (s *Service) InstallUpdate() error {
	started, err := s.updater.Install(true)
	if err != nil || !started {
		return err
	}
	application.Get().Quit()
	return nil
}

// Quit ends Cosmic, and installs what is ready. It is only for the person's own
// wish: when Windows shuts down, there is no time for an installer.
func Quit(s *Service) {
	if s.engine.Settings().AutoUpdate {
		if _, err := s.updater.Install(false); err != nil {
			log.Println(err)
		}
	}
	application.Get().Quit()
}

// Uninstall forgets the browsers, the apps with AI agents, the start with Windows, and the torrents. It works before the app runs.
func Uninstall(bridge *browser.Bridge, apps *agent.Apps) {
	for _, app := range apps.List() {
		if app.SetUp {
			if err := apps.Disconnect(app.ID); err != nil {
				log.Println("could not take Cosmic out of an app:", err)
			}
		}
	}
	for _, b := range bridge.Browsers() {
		if b.SetUp {
			if err := bridge.Disconnect(b.ID); err != nil {
				log.Println("could not disconnect a browser:", err)
			}
		}
	}
	if assoc.Now().On {
		if err := assoc.Set(false, HiddenFlag); err != nil {
			log.Println("could not leave the torrents to others:", err)
		}
	}
	if err := startWithSystem(false); err != nil {
		log.Println("could not stop the start with Windows:", err)
	}
}
