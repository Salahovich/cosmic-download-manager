// Package guard checks finished files for threats, and only on this computer:
// what the antivirus says, whether a file is what its name says, and who made a program.
package guard

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

const (
	// patience is for a whole download. A folder can have very many files.
	patience = 10 * time.Minute
	// headSize is enough to tell a program or a web page from anything else.
	headSize = 1024
)

// finding is what one check says about one file.
type finding struct {
	rating model.Rating
	// weight decides between findings with the same rating.
	weight        int
	title, detail string
}

// Check looks at a finished file, or at every file in a folder. Link is where it came from.
func Check(ctx context.Context, path, link string) model.Security {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	files, folder, err := filesIn(path)
	if err != nil {
		return result([]finding{unreadable(filepath.Base(path), err)}, "", false)
	}
	findings := []finding{}
	protected := protection()
	if !protected {
		findings = append(findings, finding{model.Unsure, 1, "Not scanned", "Your antivirus is missing, off or out of date, so nobody could look for threats."})
	}
	publisher := ""
	for _, file := range files {
		if ctx.Err() != nil {
			findings = append(findings, finding{model.Unsure, 2, "Not fully checked", "The check took too long, so Cosmic stopped it."})
			break
		}
		name := filepath.Base(file)
		if found := look(file, name); found != nil {
			findings = append(findings, *found)
		}
		if protected {
			if found := scan(ctx, file, sourceOf(link)); found != nil {
				findings = append(findings, *found)
				if found.rating == model.Bad {
					// It may be gone by now, and there is no need to know more.
					continue
				}
			}
		}
		if !hasPublisher(name, folder) {
			continue
		}
		who, found := maker(ctx, file, name)
		if found != nil {
			findings = append(findings, *found)
		} else if !folder {
			publisher = who
		}
	}
	return result(findings, publisher, protected)
}

func result(findings []finding, publisher string, protected bool) model.Security {
	worst := finding{rating: model.Good, title: "No threats found", detail: "Your antivirus found nothing in it."}
	if publisher != "" {
		worst.detail += " It is signed by " + publisher + "."
	}
	rank := []model.Rating{model.Good, model.Unsure, model.Bad}
	for _, one := range findings {
		more := slices.Index(rank, one.rating) - slices.Index(rank, worst.rating)
		if more > 0 || more == 0 && one.weight > worst.weight {
			worst = one
		}
	}
	return model.Security{Rating: worst.rating, Title: worst.title, Detail: worst.detail}
}

func filesIn(path string) (files []string, folder bool, err error) {
	about, err := os.Stat(path)
	if err != nil || !about.IsDir() {
		return []string{path}, false, err
	}
	err = filepath.WalkDir(path, func(file string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			files = append(files, file)
		}
		return err
	})
	return files, true, err
}

// sourceOf leaves out the path of a link, which can hold a secret.
func sourceOf(link string) string {
	if from, err := url.Parse(link); err == nil && from.Host != "" && strings.HasPrefix(from.Scheme, "http") {
		return from.Scheme + "://" + from.Host + "/"
	}
	return "about:internet"
}

func unreadable(name string, err error) finding {
	if Infected(err) {
		return threat(name)
	}
	log.Println("could not check a file:", err)
	if errors.Is(err, fs.ErrNotExist) {
		return finding{model.Unsure, 4, "The file is gone", "Something removed " + name + " before Cosmic could check it. That can be your antivirus."}
	}
	return finding{model.Unsure, 2, "Not fully checked", "Cosmic could not read " + name + "."}
}

func threat(name string) finding {
	return finding{model.Bad, 3, "Threat found", "Your antivirus found something dangerous in " + name + ". Cosmic does not open it, and it may be gone already."}
}

var (
	// harmless are what people open without a second thought.
	harmless = words("pdf doc docx xls xlsx ppt pptx txt rtf jpg jpeg png gif mp4 mp3 mkv avi wav")
	// runs are the endings that Windows starts as a program.
	runs = words("exe scr com pif cpl msi msix msixbundle appx appxbundle bat cmd ps1 vbs vbe js jse wsf wsh hta lnk jar")
	// apart are those that count among many files. Others, such as scripts, belong to many programs.
	apart = words("exe scr com pif msi msix msixbundle appx appxbundle")
	// notPages cannot begin like a web page.
	notPages = words("pdf docx xlsx pptx epub")
)

func words(text string) map[string]bool {
	all := map[string]bool{}
	for _, one := range strings.Fields(text) {
		all[one] = true
	}
	return all
}

func endingOf(name string) string {
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
}

func hasPublisher(name string, folder bool) bool {
	if folder {
		return apart[endingOf(name)]
	}
	return runs[endingOf(name)]
}

// look compares the name of a file with what it begins with.
func look(path, name string) *finding {
	ending := endingOf(name)
	if inner := endingOf(strings.TrimSuffix(name, filepath.Ext(name))); runs[ending] && harmless[inner] {
		// Windows hides the last ending, so nobody sees it.
		return &finding{model.Bad, 2, "Disguised program", fmt.Sprintf("%s looks like a %s file, but it is a program. Cosmic does not open it.", name, strings.ToUpper(inner))}
	}
	file, err := os.Open(path)
	if err != nil {
		return new(unreadable(name, err))
	}
	defer file.Close()
	head := make([]byte, headSize)
	count, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return new(unreadable(name, err))
	}
	head = head[:count]
	kind := model.KindOf(name)
	if kind == model.Other {
		return nil
	}
	if kind != "program" && (isProgram(file, head) || isShortcut(head)) {
		return &finding{model.Bad, 2, "Disguised program", fmt.Sprintf("%s says it is a %s file, but it is a program. Cosmic does not open it.", name, strings.ToUpper(ending))}
	}
	if isPage(head) && (kind != "document" && ending != "svg" || notPages[ending]) {
		return &finding{model.Unsure, 5, "Not the right file", fmt.Sprintf("This is a web page and not a %s file. The website may want you to sign in first.", strings.ToUpper(ending))}
	}
	return nil
}

// isProgram looks for both marks of a Windows program. Two letters alone can be chance.
func isProgram(file io.ReaderAt, head []byte) bool {
	if len(head) < 64 || string(head[:2]) != "MZ" {
		return false
	}
	mark := make([]byte, 4)
	_, err := file.ReadAt(mark, int64(binary.LittleEndian.Uint32(head[60:])))
	return err == nil && string(mark) == "PE\x00\x00"
}

func isShortcut(head []byte) bool {
	return bytes.HasPrefix(head, []byte("\x4c\x00\x00\x00\x01\x14\x02\x00\x00\x00\x00\x00\xc0"))
}

func isPage(head []byte) bool {
	text := bytes.ToLower(bytes.TrimSpace(bytes.TrimPrefix(head, []byte("\xef\xbb\xbf"))))
	return bytes.HasPrefix(text, []byte("<!doctype html")) || bytes.HasPrefix(text, []byte("<html"))
}

func unknownPublisher(name string) *finding {
	return &finding{model.Unsure, 0, "Unknown publisher", "Your antivirus found nothing, but " + name + " does not prove who made it. Open it only if you trust the website."}
}
