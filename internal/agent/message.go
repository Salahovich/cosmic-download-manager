// Package agent lets AI agents use Cosmic, over the Model Context Protocol.
//
// The app that an agent lives in starts Cosmic a second time, with Flag, and
// talks to it over its input and output. That second Cosmic only knows the
// protocol. Everything it is asked for goes through a door to the Cosmic that is
// running, which decides, and shows it to the person.
package agent

import "github.com/Salahovich/cosmic-download-manager/internal/model"

// Do is what an agent wants.
type Do string

const (
	// Hello says that an app has started its agent. It does not start Cosmic.
	Hello    Do = "hello"
	Inspect  Do = "inspect"
	Find     Do = "find"
	Download Do = "download"
	List     Do = "list"
	// Status is List for some downloads. An agent that waits asks it all the time, so it does not start Cosmic.
	Status Do = "status"
	Change Do = "change"
	Cancel Do = "cancel"
	Show   Do = "show"
)

// What Change can do.
const (
	Pause    = "pause"
	Resume   = "resume"
	StartNow = "start_now"
	Snooze   = "snooze"
)

// MostLinks is how many downloads an agent can ask for at once.
const MostLinks = 100

type Request struct {
	Do Do `json:"do"`
	// Agent is the name that the person sees.
	Agent string `json:"agent"`
	// App is its id when Cosmic knows it.
	App string `json:"app,omitempty"`
	// Link is for Inspect and Find.
	Link string `json:"link,omitempty"`
	// Inside also lists the files in an archive.
	Inside bool   `json:"inside,omitempty"`
	Depth  string `json:"depth,omitempty"`

	Wanted []Wanted `json:"wanted,omitempty"`
	Folder string   `json:"folder,omitempty"`
	Group  string   `json:"group,omitempty"`
	// StartAt is in milliseconds since 1970, for Download and Change.
	StartAt  *int64 `json:"startAt,omitempty"`
	OneByOne bool   `json:"oneByOne,omitempty"`

	// IDs are those of downloads, and of questions to the person.
	IDs    []string `json:"ids,omitempty"`
	Change string   `json:"change,omitempty"`
	// Only is a state that List looks for.
	Only string `json:"only,omitempty"`
	Most int    `json:"most,omitempty"`
}

// Wanted is one file that an agent asks for.
type Wanted struct {
	URL      string `json:"url" jsonschema:"http, https or magnet link"`
	Name     string `json:"name,omitempty" jsonschema:"file name to save as; leave out to use the name the server gives"`
	Quality  string `json:"quality,omitempty" jsonschema:"for a video page: best, audio, or the most lines of the picture such as 1080; leave out for the person's own choice"`
	Files    []int  `json:"files,omitempty" jsonschema:"numbers of the files to take from a torrent or an archive, as inspect_link lists them; leave out for all"`
	Checksum string `json:"checksum,omitempty" jsonschema:"expected MD5 or SHA checksum; Cosmic compares the finished file with it"`
}

type Reply struct {
	// Problem says why nothing was done.
	Problem string           `json:"problem,omitempty"`
	Info    *model.LinkInfo  `json:"info,omitempty"`
	Found   *model.SiteFiles `json:"found,omitempty"`
	Items   []Item           `json:"items,omitempty"`
	// All is how many there are, when Items has only some of them.
	All int `json:"all,omitempty"`
}

// State is how far a download is, in the words that an agent reads.
type State string

const (
	// Asking waits for the person to say yes or no.
	Asking      State = "waiting_for_person"
	Declined    State = "declined_by_person"
	Withdrawn   State = "cancelled"
	Refused     State = "refused"
	Queued      State = "queued"
	Snoozed     State = "snoozed"
	Offline     State = "waiting_for_internet"
	Downloading State = "downloading"
	Checking    State = "checking"
	Paused      State = "paused"
	Finished    State = "finished"
	Failed      State = "failed"
	Unknown     State = "not_in_list"
)

// Settled tells whether nothing happens any more without somebody doing something.
func (s State) Settled() bool {
	switch s {
	case Asking, Queued, Offline, Downloading, Checking:
		return false
	}
	return true
}

// Item is a download, or a question about one, as an agent sees it.
type Item struct {
	ID    string `json:"id,omitempty" jsonschema:"use it with the other tools; it changes once from ask-… to a number when the person agrees"`
	URL   string `json:"url,omitempty"`
	Name  string `json:"name,omitempty"`
	State State  `json:"state"`
	// Question is the id that the download had while the person was asked.
	Question string `json:"question,omitempty" jsonschema:"the ask-… id this download was requested with"`
	Size     int64  `json:"size,omitempty" jsonschema:"bytes"`
	Received int64  `json:"received,omitempty" jsonschema:"bytes"`
	Speed    int64  `json:"bytes_per_second,omitempty"`
	Left     int64  `json:"seconds_left,omitempty"`
	StartAt  string `json:"starts_at,omitempty"`
	Folder   string `json:"folder,omitempty"`
	// Path is only there for a finished file that nothing speaks against.
	Path string `json:"path,omitempty" jsonschema:"where the finished file or folder is"`
	// Problem is what went wrong, and what can be done about it.
	Problem  string `json:"problem,omitempty"`
	Security string `json:"security,omitempty" jsonschema:"what Cosmic's security check says about the finished file"`
	Checksum string `json:"checksum,omitempty" jsonschema:"matches or differs, when one was expected"`
}
