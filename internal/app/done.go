package app

import (
	"context"
	"log"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/power"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// SetWhenDone takes "sleep", "shutdown", "quit", or nothing to take it back.
func (s *Service) SetWhenDone(action string) error { return s.engine.SetWhenDone(action) }

// DoNow skips the rest of the last minute.
func (s *Service) DoNow() { s.engine.DoNow() }

// Checksum calculates the checksum of a finished file, and compares it when there is one to compare with.
func (s *Service) Checksum(ctx context.Context, id, expected string) (model.Checksum, error) {
	return s.engine.Checksum(ctx, id, expected)
}

// lastMinute makes sure that the person sees it coming.
func (s *Service) lastMinute(action string) {
	if s.show != nil {
		s.show()
	}
	title := map[string]string{
		model.SleepWhenDone:    "Your computer goes to sleep in a minute",
		model.ShutDownWhenDone: "Your computer shuts down in a minute",
		model.QuitWhenDone:     "Cosmic closes in a minute",
	}[action]
	s.notify(notifications.NotificationOptions{ID: "when-done", Title: title, Body: "All downloads are done. Open Cosmic to stop this."})
}

// done does what the person wanted when nothing is left to download.
func (s *Service) done(action string) {
	var err error
	switch action {
	case model.QuitWhenDone:
		application.Get().Quit()
	case model.SleepWhenDone:
		err = power.Sleep()
	case model.ShutDownWhenDone:
		err = power.ShutDown()
	}
	if err != nil {
		log.Println("could not do it when all was done:", err)
		s.notify(notifications.NotificationOptions{ID: "when-done", Title: "Windows did not let Cosmic do this", Body: err.Error()})
	}
}

func (s *Service) notify(options notifications.NotificationOptions) {
	if err := s.notifier.SendNotification(options); err != nil {
		log.Println("could not show a notification:", err)
	}
}
