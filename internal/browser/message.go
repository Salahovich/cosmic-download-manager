// Package browser is the way from a browser extension to Cosmic, and back.
//
// A browser cannot talk to a running program. It starts one, writes a single
// question to it and reads a single answer. That program is Cosmic itself: this
// second Cosmic passes the question on to the first and ends.
package browser

import (
	"github.com/Salahovich/cosmic-download-manager/internal/door"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

const (
	mostAsked = door.Most
	// Browsers do not accept longer answers.
	mostAnswered = 1 << 20
	mostLinks    = 500
)

// What the extension asks.
const (
	// Hello tells that the extension is there. Status asks whether Cosmic runs. Neither starts it.
	Hello  = "hello"
	Status = "status"
	// Offer is one file that the browser is about to download. It waits for the answer.
	Offer = "offer"
	// Add has links that the person chose.
	Add  = "add"
	Show = "show"
)

type Request struct {
	Type    string `json:"type"`
	Browser string `json:"browser"`
	Links   []Link `json:"links"`
}

type Link struct {
	URL string `json:"url"`
	// The browser only knows these for a file it is about to download.
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
	// Least is the size from which on the person wants Cosmic to take files.
	Least int64 `json:"least"`
	// Page is where one video can be watched. It is there for a video that was playing.
	Page   string        `json:"page"`
	Access *model.Access `json:"access"`
}

type Reply struct {
	OK      bool `json:"ok"`
	Running bool `json:"running"`
	// Taken tells the browser to stop its own download.
	Taken  bool   `json:"taken"`
	Reason string `json:"reason,omitempty"`
}
