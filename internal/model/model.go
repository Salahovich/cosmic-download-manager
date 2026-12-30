// Package model holds the shapes that the interface, the engine and the
// database share. The JSON matches frontend/src/backend/types.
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
	// Agent is the name of the AI agent that asked for it. Empty for what the person added.
	Agent string `json:"agent,omitempty"`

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

// Group keeps unfinished downloads together in the list.
type Group struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Collapsed bool   `json:"collapsed"`
}
