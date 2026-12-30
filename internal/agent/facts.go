package agent

import "github.com/Salahovich/cosmic-download-manager/internal/model"

const (
	// A model has to read all of it.
	mostEntries = 200
	mostFound   = 500
)

// linkFacts is what an agent learns about a link.
type linkFacts struct {
	URL  string `json:"url" jsonschema:"use this one for download; it can differ from the one you gave"`
	Name string `json:"name"`
	Kind string `json:"kind" jsonschema:"video, audio, image, document, archive, program or other"`
	Size int64  `json:"size,omitempty" jsonschema:"bytes; left out when the server does not say"`
	// Resumable is only interesting for a file.
	Resumable bool    `json:"resumable,omitempty"`
	Page      bool    `json:"web_page,omitempty" jsonschema:"true for a web page and not a file; try find_files"`
	Torrent   bool    `json:"torrent,omitempty"`
	Seconds   float64 `json:"video_seconds,omitempty"`
	// Qualities are for a video.
	Qualities []quality `json:"qualities,omitempty"`
	Playlist  []entry   `json:"playlist,omitempty" jsonschema:"the videos of a playlist; download them by their own urls"`
	Files     []inside  `json:"files,omitempty" jsonschema:"the files in a torrent or an archive"`
	All       int       `json:"all,omitempty" jsonschema:"how many videos or files there are, when not all are listed"`
	Note      string    `json:"note,omitempty"`
}

type quality struct {
	ID   string `json:"id"`
	Size int64  `json:"size,omitempty" jsonschema:"about, in bytes"`
}

type entry struct {
	URL     string  `json:"url"`
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds,omitempty"`
}

type inside struct {
	Number int    `json:"number"`
	Path   string `json:"path"`
	Size   int64  `json:"size"`
}

func factsOf(info model.LinkInfo) linkFacts {
	facts := linkFacts{
		URL: info.URL, Name: info.Name, Kind: string(info.Kind), Resumable: info.Resumable && !info.Torrent,
		Page: info.Page && !info.Video, Torrent: info.Torrent, Seconds: info.Seconds,
	}
	if info.Size != nil {
		facts.Size = *info.Size
	}
	for _, q := range info.Qualities {
		one := quality{ID: q.ID}
		if q.Size != nil {
			one.Size = *q.Size
		}
		facts.Qualities = append(facts.Qualities, one)
	}
	for _, e := range info.Entries[:min(len(info.Entries), mostEntries)] {
		facts.Playlist = append(facts.Playlist, entry{URL: e.URL, Name: e.Name, Seconds: e.Seconds})
	}
	for _, f := range info.Files[:min(len(info.Files), mostEntries)] {
		facts.Files = append(facts.Files, inside{Number: f.Index, Path: f.Path, Size: f.Size})
	}
	if all := max(info.Total, len(info.Entries), len(info.Files)); all > mostEntries {
		facts.All = all
	}
	switch {
	case info.NeedsTools:
		facts.Note = "This is a video, and Cosmic has to set up its video tools once before it can say more. download still works: Cosmic asks the user to set them up."
	case info.Torrent && len(info.Files) == 0:
		facts.Note = "Nobody has told Cosmic yet which files are in this torrent. download still works."
	}
	return facts
}

type foundFiles struct {
	Title string      `json:"title,omitempty"`
	Files []foundFile `json:"files"`
	All   int         `json:"all,omitempty" jsonschema:"how many files there are, when not all are listed"`
	Pages int         `json:"pages_read,omitempty"`
	Note  string      `json:"note,omitempty"`
}

type foundFile struct {
	URL  string `json:"url"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

func filesOf(found model.SiteFiles) foundFiles {
	result := foundFiles{Title: found.Title, Files: []foundFile{}, Pages: found.Pages}
	for _, f := range found.Files[:min(len(found.Files), mostFound)] {
		result.Files = append(result.Files, foundFile{URL: f.URL, Name: f.Name, Kind: string(f.Kind)})
	}
	if len(found.Files) > mostFound {
		result.All = len(found.Files)
	}
	if found.More {
		result.Note = "The website is large, and this is only a part of it."
	}
	return result
}
