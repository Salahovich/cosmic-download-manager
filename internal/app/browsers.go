package app

import (
	"context"
	"log"

	"github.com/Salahovich/cosmic-download-manager/internal/browser"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// BrowserLink is a link that waits for the window. The name is empty unless the browser knew it.
type BrowserLink struct {
	URL  string `json:"url"`
	Name string `json:"name"`
}

// ListenToBrowsers answers the browser extension. Show brings the window to the front.
func ListenToBrowsers(s *Service, show func()) {
	if err := s.bridge.Refresh(); err != nil {
		log.Println("could not renew the browser extension:", err)
	}
	listener, err := s.bridge.Listen(func(request browser.Request) browser.Reply { return s.answer(request, show) })
	if err != nil {
		log.Println("could not listen to browsers:", err)
		return
	}
	s.listener = listener
}

func (s *Service) answer(request browser.Request, show func()) browser.Reply {
	switch request.Type {
	case browser.Hello, browser.Status:
		application.Get().Event.Emit("browsers", nil)
	case browser.Show:
		go show()
	case browser.Offer:
		if len(request.Links) != 1 {
			return browser.Reply{Reason: "An offer has one file."}
		}
		// The browser goes on by itself with what Cosmic could not get.
		link := request.Links[0]
		s.engine.Remember(link.URL, link.Access)
		if err := s.engine.Fits(context.Background(), link.URL, link.Type, link.Size, link.Least); err != nil {
			return browser.Reply{OK: true, Reason: err.Error()}
		}
		if err := s.take(request.Links, show); err != nil {
			return browser.Reply{OK: true, Reason: err.Error()}
		}
		return browser.Reply{OK: true, Taken: true}
	case browser.Add:
		for _, link := range request.Links {
			if err := s.engine.CheckLink(link.URL); err != nil {
				return browser.Reply{Reason: err.Error()}
			}
			s.engine.Remember(link.URL, link.Access)
		}
		if len(request.Links) != 1 || s.engine.Settings().AskBrowserLinks {
			s.stage(request.Links, show)
			break
		}
		// A page needs choices. Finding out can take a moment, and the browser does not wait for it.
		go func() {
			link := request.Links[0]
			if s.engine.Fits(context.Background(), link.URL, "", 0, 0) != nil || s.take(request.Links, show) != nil {
				s.stage(request.Links, show)
			}
		}()
	default:
		return browser.Reply{Reason: "This Cosmic does not know what the extension asks. Install the newest one."}
	}
	return browser.Reply{OK: true}
}

// take downloads a file at once, or asks in the window, whatever the person has chosen.
func (s *Service) take(links []browser.Link, show func()) error {
	if s.engine.Settings().AskBrowserLinks {
		s.stage(links, show)
		return nil
	}
	link := links[0]
	if err := s.engine.Add([]model.NewDownload{{URL: link.URL, Name: link.Name, Connections: s.engine.Settings().Connections}}, ""); err != nil {
		return err
	}
	name := link.Name
	if name == "" {
		name = model.NameFromLink(link.URL)
	}
	if err := s.notifier.SendNotification(notifications.NotificationOptions{ID: "browser", Title: "Download started", Body: name}); err != nil {
		log.Println("could not show a notification:", err)
	}
	return nil
}

// stage keeps links until the page of the window takes them. It may not be there yet.
func (s *Service) stage(links []browser.Link, show func()) {
	s.mu.Lock()
	for _, link := range links {
		s.links = append(s.links, BrowserLink{URL: link.URL, Name: link.Name})
	}
	s.mu.Unlock()
	application.Get().Event.Emit("links", nil)
	go show()
}

// TakeLinks returns the links from browsers that nobody has taken yet.
func (s *Service) TakeLinks() []BrowserLink {
	s.mu.Lock()
	defer s.mu.Unlock()
	links := s.links
	s.links = nil
	if links == nil {
		links = []BrowserLink{}
	}
	return links
}

func (s *Service) Browsers() []browser.Browser { return s.bridge.Browsers() }

func (s *Service) SetUpBrowser(id string) error { return s.bridge.SetUp(id) }

func (s *Service) DisconnectBrowser(id string) error { return s.bridge.Disconnect(id) }

// ShowExtension opens the folder with what the browser has to load.
func (s *Service) ShowExtension(id string) error {
	for _, found := range s.bridge.Browsers() {
		if found.ID == id {
			return application.Get().Env.OpenFileManager(found.Extension, true)
		}
	}
	return nil
}
