package model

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
