package video

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

func TestDownloadsAndJoins(t *testing.T) {
	t.Parallel()
	for _, streamed := range []bool{false, true} {
		s := newSite(t)
		s.streamed = streamed
		folder := filepath.Join(t.TempDir(), "x.cosmic")
		os.Mkdir(folder, 0o755)
		a := s.start(t, folder, "1080")
		a.right(t, s.picture, s.sound)
		if a.name != "A film: part 1.mp4" {
			t.Errorf("name %q", a.name)
		}
		whole := int64(len(s.picture) + len(s.sound))
		if p := a.Progress(); p.Received != whole || p.Info.Size != whole {
			t.Errorf("progress: %d of %d, not %d", p.Received, p.Info.Size, whole)
		}
		a = s.start(t, folder, Audio)
		a.right(t, s.sound)
		if a.name != "A film: part 1.m4a" {
			t.Errorf("name %q", a.name)
		}
		if err := Clean(folder); err != nil {
			t.Error(err)
		}
	}
}

func TestContinuesWithNewAddresses(t *testing.T) {
	t.Parallel()
	for _, streamed := range []bool{false, true} {
		s := newSite(t)
		s.streamed, s.speed = streamed, 1_000_000
		folder := t.TempDir()
		a := s.start(t, folder, Best)
		stopped := errors.New("stopped")
		ctx, cancel := context.WithCancelCause(t.Context())
		var watching sync.WaitGroup
		watching.Go(func() {
			// Pieces that are on their way are lost, so some must have arrived before.
			for a.Progress().Received < 5<<19 {
				time.Sleep(5 * time.Millisecond)
			}
			cancel(stopped)
		})
		if _, err := a.Run(ctx); !errors.Is(err, stopped) {
			t.Fatal(err)
		}
		watching.Wait()
		s.token.Add(1) // what the page said before is worth nothing now
		s.sent.Store(0)
		a = s.start(t, folder, Best)
		a.right(t, s.picture, s.sound)
		if sent, whole := s.sent.Load(), int64(len(s.picture)+len(s.sound)); sent > whole-600_000 {
			t.Errorf("streamed %v: %d of %d bytes were sent again", streamed, sent, whole)
		}
	}
}

func TestAddressesThatExpireWhileItRuns(t *testing.T) {
	t.Parallel()
	for _, streamed := range []bool{false, true} {
		s := newSite(t)
		s.streamed, s.speed = streamed, 700_000
		a := s.start(t, t.TempDir(), Best)
		go func() {
			for a.Progress().Received < 1<<20 {
				time.Sleep(5 * time.Millisecond)
			}
			s.token.Add(1)
		}()
		a.right(t, s.picture, s.sound)
		if s.reads.Load() != 2 {
			t.Errorf("read the page %d times", s.reads.Load())
		}
	}
}

func TestAnotherVideoInTheSameFolderStartsAgain(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	folder := t.TempDir()
	s.start(t, folder, Best).right(t, s.picture, s.sound)
	s.picture, s.sound = content(3, 3<<20), content(4, 500_000)
	a := s.start(t, folder, Best)
	a.options.Link += "?v=2"
	a.right(t, s.picture, s.sound)
}

// YouTube does not offer the same formats every time.
func TestStaysWithTheFormatsItBegan(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	folder := t.TempDir()
	first := s.start(t, folder, Best)
	first.right(t, s.picture, s.sound)
	s.change = func(page map[string]any) {
		page["formats"] = append(page["formats"].([]any), map[string]any{
			"format_id": "better", "url": s.URL + "/better", "protocol": "https", "height": 2160, "vcodec": "avc1", "acodec": "none",
		})
	}
	s.sent.Store(0)
	s.speed = 1 << 30
	s.start(t, folder, Best).right(t, s.picture, s.sound)
	if s.sent.Load() != 0 {
		t.Errorf("downloaded %d bytes again", s.sent.Load())
	}
	if picture, _ := (record{}).keep(&page{Formats: []format{{ID: "a", URL: "x", Protocol: "https"}}}, Best); picture == nil {
		t.Error("chose nothing without an earlier run")
	}
}

func TestWaitsUntilTheSiteSendsTheVideo(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.change = func(page map[string]any) {
		s.opens.Store(time.Now().UnixMilli() + 700)
		for _, f := range page["formats"].([]any) {
			f.(map[string]any)["available_at"] = float64(s.opens.Load()) / 1000
		}
	}
	if _, err := s.start(t, t.TempDir(), Best).Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s.refused.Load() > 0 || s.reads.Load() != 1 {
		t.Errorf("came too early %d times and read the page %d times", s.refused.Load(), s.reads.Load())
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	later := &format{AvailableAt: float64(time.Now().Unix() + 30)}
	if err := waitFor(ctx, []*stream{{format: later}}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a pause while waiting gave %v", err)
	}
}

func TestNeverSendsTheVideo(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.change = func(page map[string]any) { s.token.Add(1) }
	var failure *model.Failure
	if _, err := s.start(t, t.TempDir(), Best).Run(t.Context()); !errors.As(err, &failure) || !strings.Contains(failure.Message, "refused") {
		t.Errorf("gave %v", err)
	}
	if s.reads.Load() > 4 {
		t.Errorf("read the page %d times", s.reads.Load())
	}
}

func TestCleanKeepsOtherFiles(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "x.cosmic")
	os.MkdirAll(folder, 0o755)
	for _, name := range []string{pictureFile, recordFile, "diary.txt"} {
		os.WriteFile(filepath.Join(folder, name), nil, 0o644)
	}
	if Clean(folder) == nil {
		t.Error("said nothing about the folder that is still there")
	}
	left, _ := os.ReadDir(folder)
	if len(left) != 1 || left[0].Name() != "diary.txt" {
		t.Errorf("left %v", left)
	}
}
