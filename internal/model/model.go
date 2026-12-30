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
	// Looking is for a torrent whose files nobody has told yet.
	Looking Step = "looking"
	// Offline is for a queued download that waits for the internet.
	Offline Step = "offline"
	// Checking is for a finished one that is compared with its checksum.
	Checking Step = "checking"
	// Unpacking is for files out of an archive.
	Unpacking Step = "unpacking"
	// Scanning is for a finished one that is checked for threats.
	Scanning Step = "scanning"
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
	// Security is what the check of the finished file has found. Nil when nobody wanted one.
	Security *Security `json:"security,omitempty"`
	// Torrent is set for a download that comes from other people.
	Torrent *Torrent `json:"torrent,omitempty"`
	// Inside is set when only some files of an archive are wanted.
	Inside *Inside `json:"inside,omitempty"`

	// Path is where the bytes are now: the .cosmic file, later the finished one.
	Path string `json:"-"`
	// ETag and LastModified prove that the file on the server is still the same.
	ETag         string `json:"-"`
	LastModified string `json:"-"`
	// Access is how the browser would have asked, for a download that came from one.
	Access *Access `json:"-"`
}

// FindKind goes by the name, except for a folder of files.
func (d *Download) FindKind() Kind {
	if d.Torrent != nil && (d.Torrent.Many || d.Torrent.Files == 0) {
		return d.Torrent.Kind
	}
	if d.Inside != nil && d.Inside.Many {
		return d.Inside.Kind
	}
	return KindOf(d.Name)
}

// Rating is how a security check ends.
type Rating string

const (
	Good Rating = "good"
	// Unsure is for a file that nothing speaks against, but nothing proves it either.
	Unsure Rating = "unsure"
	Bad    Rating = "bad"
)

// Security is the result of a security check, in words for a person. It is
// never changed in place, because copies of a download share it.
type Security struct {
	// Rating is empty until the check is done.
	Rating Rating `json:"rating"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// Torrent is what a download has on top when it comes from other people. It is
// never changed in place, because copies of a download share it.
type Torrent struct {
	Hash string `json:"hash"`
	// Files is how many there are, or 0 while nobody has told.
	Files int `json:"files"`
	// Skip are the numbers of the files that are not wanted.
	Skip []int `json:"skip"`
	// Many is true for a folder with files.
	Many bool `json:"many"`
	// Kind is what most of the bytes are.
	Kind     Kind  `json:"kind"`
	Uploaded int64 `json:"uploaded"`
	// Sharing is true while a finished torrent is given to others.
	Sharing bool `json:"sharing"`
	// Goal is how much to give before that ends. 0 goes on until the person stops it.
	Goal int64 `json:"goal"`

	// These are only true for this moment.
	Peers       int     `json:"peers"`
	Seeds       int     `json:"seeds"`
	UploadSpeed float64 `json:"uploadSpeed"`
}

// Inside is what a download has on top when it is a choice of the files in a ZIP, 7z, RAR or ISO
// file. It never changes.
type Inside struct {
	// Files is how many were chosen, and All how many there are.
	Files int `json:"files"`
	All   int `json:"all"`
	// Many is true when the result is a folder.
	Many bool `json:"many"`
	// Kind is what most of the bytes are.
	Kind Kind `json:"kind"`
	// Format is the ending of the archive. The empty one is a ZIP file.
	Format string `json:"format,omitempty"`
	// Plan is long, and the interface does not need it.
	Plan Plan `json:"-"`
}

// Plan says how to get the chosen files.
type Plan struct {
	// Pick are the numbers of the files as the one who unpacks counts them, and Paths where they go in the folder.
	Pick  []int    `json:"pick"`
	Paths []string `json:"paths"`
	// Places are the stretches of each file. Only an ISO file needs them, because others say it themselves.
	Places [][]Range `json:"places,omitempty"`
	// Ranges are the stretches of the archive that are needed, in order.
	Ranges []Range `json:"ranges"`
	// Total is the size of the archive, and Unpacked that of the chosen files.
	Total    int64 `json:"total"`
	Unpacked int64 `json:"unpacked"`
}

// Range has the bytes from Start up to End, without End.
type Range struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
}

// TorrentFile is one file in a torrent, or in an archive.
type TorrentFile struct {
	Index int `json:"index"`
	// Path is inside the folder of the torrent, with / between the parts.
	Path string `json:"path"`
	Size int64  `json:"size"`
	// Packed is how much of an archive has to be there for it.
	Packed int64 `json:"packed,omitempty"`
	// Block is the same for files that are packed together. Then the largest Packed of the chosen ones is enough for all of them.
	Block int `json:"block,omitempty"`
	// Received is only known for a download in the list.
	Received int64 `json:"received"`
}

// Peer is somebody else with the same torrent.
type Peer struct {
	Address string `json:"address"`
	// Program is what the other one says it uses.
	Program string `json:"program"`
	// Has is the part of the torrent that the other one has, from 0 to 1.
	Has float64 `json:"has"`
	// Down is what comes from there, and Up what goes there, in bytes per second.
	Down float64 `json:"down"`
	Up   float64 `json:"up"`
}

// Swarm is what the details of a torrent show.
type Swarm struct {
	Files []TorrentFile `json:"files"`
	Peers []Peer        `json:"peers"`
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
	// UploadLimit is for all torrents together, in bytes per second. 0 means no limit.
	UploadLimit int64 `json:"uploadLimit"`
	// Share is how long a finished torrent is given to others: "even" until they got as
	// much as the person did, "always" until it is stopped, or "never".
	Share string `json:"share"`
	// KnowsTorrents is true once the person has read how torrents work.
	KnowsTorrents bool `json:"knowsTorrents"`
	// AutoUpdate looks for a newer Cosmic from time to time.
	AutoUpdate bool `json:"autoUpdate"`
	// SecurityCheck looks for threats in each finished file.
	SecurityCheck bool `json:"securityCheck"`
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
		Share:              ShareEven,
		AutoUpdate:         true,
		SecurityCheck:      true,
	}
}

const (
	ShareEven   = "even"
	ShareAlways = "always"
	ShareNever  = "never"
)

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
