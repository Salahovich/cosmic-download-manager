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

// The same lists as in frontend/src/lib/links.ts. A test compares them.
var extensions = map[Kind]string{
	Video:      "mp4 mkv webm mov avi m4v mpg mpeg ts flv wmv 3gp 3g2 ogv vob mts m2ts f4v asf rmvb",
	Audio:      "mp3 flac wav m4a ogg opus aac wma aiff aif alac ape mka amr mid midi weba m4b aax m3u m3u8 pls",
	"image":    "jpg jpeg png gif webp avif svg heic heif tif tiff bmp ico jfif jxl tga icns psd psb xcf kra ai eps cdr raw cr2 cr3 nef arw dng orf rw2 raf fig sketch indd",
	"document": "pdf doc docx docm odt rtf pages xls xlsx xlsm xlsb ods numbers csv tsv ppt pptx pptm pps ppsx odp key txt md log tex epub mobi azw azw3 fb2 cbz cbr djvu xps json xml yaml yml srt vtt ass eml ics",
	"archive":  "zip rar 7z tar gz xz bz2 zst tgz tbz2 txz lz lzma lz4 cab arj iso img vhd vhdx vmdk qcow2 ova wim",
	"program":  "exe msi msix msixbundle appx apk apks xapk aab ipa dmg pkg deb rpm appimage run flatpak snap jar crx xpi vsix bat cmd ps1 sh",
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
