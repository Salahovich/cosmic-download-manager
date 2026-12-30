package app

import (
	"context"
	"log"

	"github.com/Salahovich/cosmic-download-manager/internal/assoc"
	"github.com/Salahovich/cosmic-download-manager/internal/browser"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/video"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// BrowserLink is a link that waits for the window. The name is empty unless the browser knew it.
type BrowserLink struct {
	URL  string `json:"url"`
	Name string `json:"name"`
	// Info is there when Cosmic has asked the server already, so that nobody has to wait for it again.
	Info *model.LinkInfo `json:"info,omitempty"`
	// Asked is there when an AI agent wants it.
	Asked *Asked `json:"asked,omitempty"`
}

// ListenToBrowsers answers the browser extension. Show brings the window to the front.
func ListenToBrowsers(s *Service, show func()) {
	if err := s.bridge.Refresh(); err != nil {
		log.Println("could not renew the browser extension:", err)
	}
	if err := assoc.Refresh(HiddenFlag); err != nil {
		log.Println("could not renew the link to torrents:", err)
	}
	s.show = show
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
		info, err := s.engine.Fits(context.Background(), link.URL, link.Type, link.Size, link.Least)
		if err != nil {
			return browser.Reply{OK: true, Reason: err.Error()}
		}
		if err := s.take(link, info, show); err != nil {
			return browser.Reply{OK: true, Reason: err.Error()}
		}
		return browser.Reply{OK: true, Taken: true}
	case browser.Add:
		for index := range request.Links {
			request.Links[index] = playing(request.Links[index])
			link := request.Links[index]
			if err := s.engine.CheckLink(link.URL); err != nil {
				return browser.Reply{Reason: err.Error()}
			}
			s.engine.Remember(link.URL, link.Access)
		}
		if len(request.Links) != 1 {
			links := []BrowserLink{}
			for _, link := range request.Links {
				links = append(links, BrowserLink{URL: link.URL, Name: link.Name})
			}
			s.stage(links, show)
			break
		}
		if s.engine.Settings().AskBrowserLinks {
			s.ask(request.Links[0], nil, show)
			break
		}
		// A page needs choices. Finding out can take a moment, and the browser does not wait for it.
		go func() {
			link := request.Links[0]
			info, err := s.engine.Fits(context.Background(), link.URL, "", 0, 0)
			if err != nil || s.take(link, info, show) != nil {
				s.ask(link, info, show)
			}
		}()
	default:
		return browser.Reply{Reason: "This Cosmic does not know what the extension asks. Install the newest one."}
	}
	return browser.Reply{OK: true}
}

// playing chooses between the stream of a video and the page it is on. The page
// of a known site gives more: all qualities, and new addresses when the old ones expire.
func playing(link browser.Link) browser.Link {
	if link.Page != "" && video.IsPage(link.Page) {
		return browser.Link{URL: link.Page}
	}
	return link
}

// take downloads a file at once, or asks in the window, whatever the person has chosen.
func (s *Service) take(link browser.Link, info *model.LinkInfo, show func()) error {
	settings := s.engine.Settings()
	link = settle(link, info)
	if settings.AskBrowserLinks {
		s.ask(link, info, show)
		return nil
	}
	id, err := s.engine.AddOne(model.NewDownload{URL: link.URL, Name: link.Name, Connections: settings.Connections})
	if err != nil {
		return err
	}
	if settings.SmallWindow && s.openSmall(BrowserLink{URL: link.URL, Name: link.Name}, id) {
		return nil
	}
	name := link.Name
	if name == "" {
		name = model.NameFromLink(link.URL)
	}
	if err := s.notifier.SendNotification(notifications.NotificationOptions{ID: "browser", Title: s.say("Download started"), Body: name}); err != nil {
		log.Println("could not show a notification:", err)
	}
	return nil
}

// settle goes on with the magnet link when the file from the browser was a torrent.
func settle(link browser.Link, info *model.LinkInfo) browser.Link {
	if info != nil && info.Torrent {
		link.URL, link.Name = info.URL, info.Name
	}
	return link
}

// ask shows one link before it is downloaded. Info is what is known of it, or nil.
func (s *Service) ask(link browser.Link, info *model.LinkInfo, show func()) {
	link = settle(link, info)
	s.askAbout(BrowserLink{URL: link.URL, Name: link.Name, Info: info}, show)
}

func (s *Service) askAbout(link BrowserLink, show func()) {
	if !s.engine.Settings().SmallWindow || !s.openSmall(link, "") {
		s.stage([]BrowserLink{link}, show)
	}
}

// stage keeps links until the page of the window takes them. It may not be there yet.
func (s *Service) stage(links []BrowserLink, show func()) {
	s.mu.Lock()
	s.links = append(s.links, links...)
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
