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

	// Path is where the bytes are now: the .cosmic file, later the finished one.
	Path string `json:"-"`
	// ETag and LastModified prove that the file on the server is still the same.
	ETag         string `json:"-"`
	LastModified string `json:"-"`
}

// LinkInfo is what the server said about a link before it was downloaded.
type LinkInfo struct {
	URL       string `json:"url"`
	Name      string `json:"name"`
	Kind      Kind   `json:"kind"`
	Size      *int64 `json:"size,omitempty"`
	Resumable bool   `json:"resumable"`
}

type NewDownload struct {
	URL         string `json:"url"`
	Name        string `json:"name"`
	Folder      string `json:"folder"`
	Connections int    `json:"connections"`
	SpeedLimit  *int64 `json:"speedLimit"`
}

type Settings struct {
	Folder             string `json:"folder"`
	SortByKind         bool   `json:"sortByKind"`
	Simultaneous       int    `json:"simultaneous"`
	Connections        int    `json:"connections"`
	Tries              int    `json:"tries"`
	SpeedLimit         int64  `json:"speedLimit"`
	Theme              string `json:"theme"`
	Density            string `json:"density"`
	StartWithSystem    bool   `json:"startWithSystem"`
	OfferCopiedLinks   bool   `json:"offerCopiedLinks"`
	NotifyWhenFinished bool   `json:"notifyWhenFinished"`
	NotifyWhenFailed   bool   `json:"notifyWhenFailed"`
}

func DefaultSettings(folder string) Settings {
	return Settings{
		Folder:             folder,
		Simultaneous:       3,
		Tries:              5,
		Theme:              "system",
		Density:            "comfortable",
		OfferCopiedLinks:   true,
		NotifyWhenFinished: true,
		NotifyWhenFailed:   true,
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
