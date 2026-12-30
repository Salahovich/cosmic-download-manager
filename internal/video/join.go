package video

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/tools"
)

// complete tells whether a file is fine as it came from the site.
func complete(f *format, quality, extension string) bool {
	if !strings.EqualFold("."+f.Extension, extension) {
		return false
	}
	switch extension {
	case ".mp4":
		// Without sound of its own, it is a DASH stream that some players dislike.
		return quality != Audio && f.hasVideo() && f.hasAudio()
	case ".mp3":
		return !f.hasVideo()
	}
	return false
}

// extensionFor picks a container that can hold both without converting them.
func extensionFor(picture, sound *format) string {
	if picture == nil {
		switch codec := strings.ToLower(sound.Audio); {
		case strings.HasPrefix(codec, "mp3"), codec == "" && sound.Extension == "mp3":
			return ".mp3"
		case strings.HasPrefix(codec, "opus"), codec == "" && sound.Extension == "webm":
			return ".opus"
		case strings.HasPrefix(codec, "vorbis"):
			return ".ogg"
		case strings.HasPrefix(codec, "flac"):
			return ".flac"
		}
		return ".m4a"
	}
	audio := picture.Audio
	if sound != nil {
		audio = sound.Audio
	}
	if strings.HasPrefix(picture.Video, "vp8") || strings.HasPrefix(audio, "vorbis") || picture.Video == "" && picture.Extension == "webm" {
		return ".mkv"
	}
	return ".mp4"
}

const inputs = "mov,mpegts,matroska,aac,mp3,ogg,flac,flv"

// join puts picture and sound into one file, and turns a stream into a normal
// file. Nothing is converted, so nothing gets worse and it takes seconds.
func (d *Download) join(ctx context.Context, streams []*stream, extension string) (string, error) {
	paths, ready := d.reader.tools.Paths()
	if !ready || paths.FFmpeg == "" {
		return "", ErrNoTools
	}
	d.setStep(model.Joining)
	defer d.setStep("")
	to := filepath.Join(d.options.Folder, joinedFile)
	size := int64(0)
	arguments := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}
	for _, s := range streams {
		from := filepath.Join(d.options.Folder, s.name)
		if info, err := os.Stat(from); err == nil {
			size += info.Size()
		}
		// The file comes from a stranger. A playlist in disguise would make FFmpeg open other files.
		arguments = append(arguments, "-protocol_whitelist", "file", "-format_whitelist", inputs, "-i", "file:"+from)
	}
	if err := disk.Room(d.options.Folder, size); err != nil {
		return "", err
	}
	switch {
	case len(streams) == 2:
		arguments = append(arguments, "-map", "0:v:0", "-map", "1:a:0")
	case streams[0].name == soundFile:
		arguments = append(arguments, "-map", "0:a:0")
	default:
		arguments = append(arguments, "-map", "0:v:0", "-map", "0:a?")
	}
	container := map[string]string{".mp4": "mp4", ".m4a": "ipod", ".mkv": "matroska", ".mp3": "mp3", ".opus": "ogg", ".ogg": "ogg", ".flac": "flac"}[extension]
	arguments = append(arguments, "-c", "copy", "-map_metadata", "-1", "-f", container, "file:"+to)
	if _, err := tools.Run(ctx, paths.FFmpeg, arguments...); err != nil {
		if ctx.Err() != nil {
			return "", err
		}
		log.Println("could not join a video:", err)
		return "", failure("The video from %s arrived, but its parts could not be joined.", "Choose another quality with Edit, then try again.", siteOf(d.options.Link))
	}
	return to, flush(to)
}

func flush(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err == nil {
		err = errors.Join(file.Sync(), file.Close())
	}
	if err != nil {
		return &fetch.WriteError{Err: err}
	}
	return nil
}
