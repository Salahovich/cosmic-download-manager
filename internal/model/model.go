// Package model holds the shapes that the interface, the engine and the
// database share. The JSON matches frontend/src/backend/types.ts.
package model

type Status string

const (
	Queued   Status = "queued"
	Active   Status = "active"
	Paused   Status = "paused"
	Finished Status = "finished"
	Failed   Status = "failed"
)

type Step string

const (
	Preparing Step = "preparing"
	Joining   Step = "joining"
	// Offline is for a queued download that waits for the internet.
	Offline Step = "offline"
	// Checking is for a finished one that is compared with its checksum.
	Checking Step = "checking"
)

// Part is one stretch of a file, fetched by one connection.
type Part struct {
	ID int `json:"id"`
	// Start is the first byte of the stretch.
	Start  int64 `json:"start"`
	Length int64 `json:"length"`
	// Received counts bytes already on disk, from Start.
	Received int64 `json:"received"`
	// Speed is in bytes per second.
	Speed float64 `json:"speed"`
}

// Failure says what went wrong and what the person can do about it.
type Failure struct {
	Message string `json:"message"`
	Advice  string `json:"advice"`
}

func (f *Failure) Error() string { return f.Message }

type Download struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Name   string `json:"name"`
	Kind   Kind   `json:"kind"`
	Folder string `json:"folder"`
	Status Status `json:"status"`
	// Size is nil until the server says, or when it never does.
	Size     *int64  `json:"size,omitempty"`
	Received int64   `json:"received"`
	Speed    float64 `json:"speed"`
	// Parts is empty when the server sends the file as one stream.
	Parts []Part `json:"parts"`
	// Connections allowed. 0 lets the engine decide.
	Connections int `json:"connections"`
	// SpeedLimit in bytes per second replaces the global limit. Nil follows
	// the global limit, and 0 means no limit at all.
	SpeedLimit *int64 `json:"speedLimit"`
	// Seconds spent downloading, without waiting and pauses.
	Seconds    float64  `json:"seconds"`
	PeakSpeed  float64  `json:"peakSpeed"`
	Resumable  bool     `json:"resumable"`
	AddedAt    int64    `json:"addedAt"`
	FinishedAt *int64   `json:"finishedAt,omitempty"`
	Failure    *Failure `json:"failure,omitempty"`
	// Quality is set for a video from a page: "best", "audio", or the most lines
	// the picture may have, such as "1080". Empty for an ordinary file.
	Quality string `json:"quality,omitempty"`
	// Group is the id of the group it belongs to. Empty for most downloads.
	Group string `json:"group,omitempty"`
	// StartAt is when a snoozed download starts, in milliseconds. It waits as Queued.
	StartAt *int64 `json:"startAt,omitempty"`
	// OneByOne waits until nothing else runs.
	OneByOne bool `json:"oneByOne,omitempty"`
	// Step is what a download is busy with when it is not downloading.
	Step Step `json:"step,omitempty"`
	// Checksum is what the finished file should have, in small hex letters. Empty for most.
	Checksum string `json:"checksum,omitempty"`
	// Verdict is Matches or Differs once the file was compared with it.
	Verdict string `json:"verdict,omitempty"`

	// Path is where the bytes are now: the .cosmic file, later the finished one.
	Path string `json:"-"`
	// ETag and LastModified prove that the file on the server is still the same.
	ETag         string `json:"-"`
	LastModified string `json:"-"`
	// Access is how the browser would have asked, for a download that came from one.
	Access *Access `json:"-"`
}

const (
	Matches = "matches"
	Differs = "differs"
)

// Checksum is what Cosmic calculated from a file.
type Checksum struct {
	// Name is the kind, such as "SHA-256".
	Name  string `json:"name"`
	Value string `json:"value"`
	// Verdict is empty when there was nothing to compare with.
	Verdict string `json:"verdict,omitempty"`
}

// What the computer can do when everything is done.
const (
	SleepWhenDone    = "sleep"
	ShutDownWhenDone = "shutdown"
	QuitWhenDone     = "quit"
)

type WhenDone struct {
	Action string `json:"action"`
	// At is when it happens, in milliseconds. It is only set in the last minute.
	At *int64 `json:"at,omitempty"`
}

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

// Group keeps unfinished downloads together in the list.
type Group struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Collapsed bool   `json:"collapsed"`
}

// LinkInfo is what the server said about a link before it was downloaded.
type LinkInfo struct {
	URL       string `json:"url"`
	Name      string `json:"name"`
	Kind      Kind   `json:"kind"`
	Size      *int64 `json:"size,omitempty"`
	Resumable bool   `json:"resumable"`

	// Video is true for a page with a video. Its name has no extension.
	Video bool `json:"video,omitempty"`
	// NeedsTools is true when nothing more is known before the video tools are there.
	NeedsTools bool      `json:"needsTools,omitempty"`
	Seconds    float64   `json:"seconds,omitempty"`
	Qualities  []Quality `json:"qualities,omitempty"`
	// Entries are the videos of a list. Total can be more than that.
	Entries []LinkInfo `json:"entries,omitempty"`
	Total   int        `json:"total,omitempty"`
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
}

type Settings struct {
	Folder       string `json:"folder"`
	SortByKind   bool   `json:"sortByKind"`
	Simultaneous int    `json:"simultaneous"`
	Connections  int    `json:"connections"`
	Tries        int    `json:"tries"`
	SpeedLimit   int64  `json:"speedLimit"`
	Theme        string `json:"theme"`
	Density      string `json:"density"`
	// Layout is "list" or "cards".
	Layout string `json:"layout"`
	// ShowSpeed puts the total speed above the list.
	ShowSpeed bool `json:"showSpeed"`
	// NarrowSidebar leaves only the icons of the sidebar.
	NarrowSidebar bool `json:"narrowSidebar"`
	// ClosedSections are the closed parts of the list, such as "failed finished".
	ClosedSections     string `json:"closedSections"`
	StartWithSystem    bool   `json:"startWithSystem"`
	OfferCopiedLinks   bool   `json:"offerCopiedLinks"`
	NotifyWhenFinished bool   `json:"notifyWhenFinished"`
	NotifyWhenFailed   bool   `json:"notifyWhenFailed"`
	// VideoQuality is chosen until the person picks another one.
	VideoQuality string `json:"videoQuality"`
	// SignIn is where the person is signed in to video sites: empty for nowhere,
	// "firefox", or the path of a cookies.txt file.
	SignIn string `json:"signIn"`
	// AskBrowserLinks opens the window for each link from a browser. Otherwise files start at once.
	AskBrowserLinks bool `json:"askBrowserLinks"`
	// SmallWindow shows a download from a browser in a window of its own instead of the whole app.
	SmallWindow bool `json:"smallWindow"`
	// KeepAwake stops the computer from going to sleep while something is downloading.
	KeepAwake bool `json:"keepAwake"`
	// Proxy is "system", "none", or "own" for the one in the next three.
	Proxy         string `json:"proxy"`
	ProxyAddress  string `json:"proxyAddress"`
	ProxyUser     string `json:"proxyUser"`
	ProxyPassword string `json:"proxyPassword"`
}

func DefaultSettings(folder string) Settings {
	return Settings{
		Folder:             folder,
		Simultaneous:       3,
		Tries:              5,
		Theme:              "system",
		Density:            "comfortable",
		Layout:             "list",
		ShowSpeed:          true,
		OfferCopiedLinks:   true,
		NotifyWhenFinished: true,
		NotifyWhenFailed:   true,
		VideoQuality:       "1080",
		AskBrowserLinks:    true,
		SmallWindow:        true,
		KeepAwake:          true,
		Proxy:              "system",
	}
}

// FileRecord is a finished download as the statistics remember it.
type FileRecord struct {
	Name       string  `json:"name"`
	URL        string  `json:"url"`
	Kind       Kind    `json:"kind"`
	Size       int64   `json:"size"`
	Seconds    float64 `json:"seconds"`
	PeakSpeed  float64 `json:"peakSpeed"`
	FinishedAt int64   `json:"finishedAt"`
}

// HourRecord is everything downloaded during one clock hour.
type HourRecord struct {
	At    int64 `json:"at"`
	Bytes int64 `json:"bytes"`
	// Seconds in which at least one download was running.
	Seconds   float64 `json:"seconds"`
	PeakSpeed float64 `json:"peakSpeed"`
}

// History is what the statistics page is made from.
type History struct {
	Files []FileRecord `json:"files"`
	Hours []HourRecord `json:"hours"`
}
