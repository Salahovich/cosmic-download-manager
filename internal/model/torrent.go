package model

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
	// Blocks are equal slices of an unfinished torrent, in order.
	Blocks []TorrentBlock `json:"blocks"`
}

// TorrentBlock is one slice of a torrent.
type TorrentBlock struct {
	// File is the number of the file in the middle of it, or -1 for none.
	File int `json:"file"`
	// Wanted is false when it only has bytes of files that are skipped.
	Wanted bool `json:"wanted"`
	// Filled is how much of what is wanted is there, from 0 to 1.
	Filled float64 `json:"filled"`
	// Arriving is true while a piece in it is there in part.
	Arriving bool `json:"arriving"`
	// People tells how many have the rarest piece that is missing here. It is
	// nil when nothing is missing or nobody is connected.
	People *int `json:"people,omitempty"`
}
