package model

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
