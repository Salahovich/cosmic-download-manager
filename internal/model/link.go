package model

// Access is what a browser tells a server so that it sends the file. Cookies can
// hold a login, so they are never shown, logged or sent to any other website.
type Access struct {
	Referrer string   `json:"referrer,omitempty"`
	Agent    string   `json:"agent,omitempty"`
	Cookies  []Cookie `json:"cookies,omitempty"`
}

func (a *Access) Empty() bool { return a.Referrer == "" && a.Agent == "" && len(a.Cookies) == 0 }

type Cookie struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Domain string `json:"domain"`
	Path   string `json:"path"`
	Secure bool   `json:"secure"`
	// HostOnly cookies are not for subdomains.
	HostOnly bool `json:"hostOnly"`
}

// LinkInfo is what the server said about a link before it was downloaded.
type LinkInfo struct {
	URL       string `json:"url"`
	Name      string `json:"name"`
	Kind      Kind   `json:"kind"`
	Size      *int64 `json:"size,omitempty"`
	Resumable bool   `json:"resumable"`

	// Page is true for a web page, which can have files on it.
	Page bool `json:"page,omitempty"`
	// Video is true for a page with a video. Its name has no extension.
	Video bool `json:"video,omitempty"`
	// NeedsTools is true when nothing more is known before the video tools are there.
	NeedsTools bool      `json:"needsTools,omitempty"`
	Seconds    float64   `json:"seconds,omitempty"`
	Qualities  []Quality `json:"qualities,omitempty"`
	// Entries are the videos of a list. Total can be more than that.
	Entries []LinkInfo `json:"entries,omitempty"`
	Total   int        `json:"total,omitempty"`

	// Torrent is true for files that come from other people. Files is empty while nobody has told.
	Torrent bool          `json:"torrent,omitempty"`
	Files   []TorrentFile `json:"files,omitempty"`
	// Source is the .torrent file on a website that this torrent was read from. It can be downloaded instead.
	Source *LinkInfo `json:"source,omitempty"`
}

// SiteFiles are the files that a website has on its pages.
type SiteFiles struct {
	Title string     `json:"title"`
	Files []SiteFile `json:"files"`
	Pages int        `json:"pages"`
	// More is true when there was too much to look at all of it.
	More bool `json:"more"`
	// Private is how many pages the website does not want programs to read.
	Private int `json:"private"`
}

type SiteFile struct {
	URL  string `json:"url"`
	Name string `json:"name"`
	Kind Kind   `json:"kind"`
}

// Quality is one choice for a video, with about the size it would have.
type Quality struct {
	ID   string `json:"id"`
	Size *int64 `json:"size,omitempty"`
}

type NewDownload struct {
	URL         string `json:"url"`
	Name        string `json:"name"`
	Folder      string `json:"folder"`
	Connections int    `json:"connections"`
	SpeedLimit  *int64 `json:"speedLimit"`
	// Quality is only set for a video from a page.
	Quality string `json:"quality"`
	// StartAt and OneByOne are the same as in Download.
	StartAt  *int64 `json:"startAt"`
	OneByOne bool   `json:"oneByOne"`
	// Checksum can be any text with a checksum in it.
	Checksum string `json:"checksum"`
	// Skip are the numbers of the files in a torrent that are not wanted.
	Skip []int `json:"skip"`
	// Inside is true when Skip is about the files in an archive.
	Inside bool `json:"inside"`
	// Question is the one of an AI agent that this answers. The page only passes it
	// on, and never says itself who the agent is.
	Question string `json:"question"`
	Agent    string `json:"-"`
}
