package app

import (
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/Salahovich/cosmic-download-manager/internal/assoc"
	"github.com/Salahovich/cosmic-download-manager/internal/browser"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// longestTorrent is far more than a real .torrent file has.
const longestTorrent = 32 << 20

// OpenTorrents asks about what Windows has opened with Cosmic.
func OpenTorrents(s *Service, arguments []string, show func()) {
	links, files := assoc.Find(arguments)
	for _, link := range links {
		s.ask(browser.Link{URL: link}, nil, show)
	}
	for _, path := range files {
		content, err := readTorrent(path)
		if err == nil {
			info, problem := s.engine.ReadTorrent(content)
			if err = problem; err == nil {
				s.ask(browser.Link{}, &info, show)
				continue
			}
		}
		log.Println("could not open a torrent:", err)
		s.notify(notifications.NotificationOptions{ID: "torrent", Title: s.say("Cosmic cannot open this torrent"), Body: filepath.Base(path) + "\n" + s.say(err.Error())})
	}
}

func readTorrent(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, longestTorrent))
}

// TorrentApp tells whether Windows opens torrents with Cosmic.
func (s *Service) TorrentApp() assoc.Status { return assoc.Now() }

// SetTorrentApp offers Cosmic to Windows, or takes that back.
func (s *Service) SetTorrentApp(on bool) (assoc.Status, error) {
	err := assoc.Set(on, HiddenFlag)
	return assoc.Now(), err
}

// ChooseTorrentApp opens the settings of Windows.
func (s *Service) ChooseTorrentApp() error { return assoc.Choose() }
