package model

import (
	"net/url"
	"path"
	"strings"
)

type Kind string

const (
	Video Kind = "video"
	Audio Kind = "audio"
	Other Kind = "other"
)

// The same lists as in frontend/src/links.ts. A test compares them.
var extensions = map[Kind]string{
	Video:      "mp4 mkv webm mov avi m4v mpg mpeg ts",
	Audio:      "mp3 flac wav m4a ogg opus aac wma",
	"image":    "jpg jpeg png gif webp avif svg heic tif tiff bmp psd",
	"document": "pdf doc docx xls xlsx ppt pptx txt md csv epub rtf odt ods json xml",
	"archive":  "zip rar 7z tar gz xz bz2 zst tgz iso img",
	"program":  "exe msi msix apk dmg pkg deb rpm appimage jar",
}

var kindOf = func() map[string]Kind {
	kinds := map[string]Kind{}
	for kind, list := range extensions {
		for extension := range strings.FieldsSeq(list) {
			kinds[extension] = kind
		}
	}
	return kinds
}()

func KindOf(name string) Kind {
	if kind, ok := kindOf[strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))]; ok {
		return kind
	}
	return Other
}

// Folder is the name of the folder for files of this kind, or empty for the rest.
func (k Kind) Folder() string {
	return map[Kind]string{
		"video":    "Video",
		"audio":    "Music",
		"image":    "Pictures",
		"document": "Documents",
		"archive":  "Archives",
		"program":  "Programs",
	}[k]
}

// NameFromLink guesses a file name before the server was asked.
func NameFromLink(link string) string {
	parsed, err := url.Parse(link)
	if err != nil {
		return "download"
	}
	if last := path.Base(parsed.Path); last != "." && last != "/" {
		return last
	}
	return parsed.Host + ".html"
}
