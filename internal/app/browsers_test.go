package app

import (
	"testing"

	"github.com/Salahovich/cosmic-download-manager/internal/browser"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

func TestPlaying(t *testing.T) {
	stream := browser.Link{URL: "https://cdn.example/list.m3u8", Name: "One", Access: &model.Access{Agent: "Browser/1"}}
	if got := playing(stream); got != stream {
		t.Errorf("without a page: %+v", got)
	}
	stream.Page = "https://films.example/video/1"
	if got := playing(stream); got != stream {
		t.Errorf("on another website: %+v", got)
	}
	stream.Page = "https://x.com/someone/status/1"
	if got := playing(stream); got != (browser.Link{URL: stream.Page}) {
		t.Errorf("on a known site: %+v", got)
	}
}
