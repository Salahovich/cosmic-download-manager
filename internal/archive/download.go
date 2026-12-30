package archive

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// layout puts the wanted stretches of the archive one after another. So the
// unfinished file is only as large as what is in it, on any kind of drive.
type layout []model.Range

// Size is how much there is to download.
func Size(plan model.Plan) int64 {
	var size int64
	for _, r := range plan.Ranges {
		size += r.End - r.Start
	}
	return size
}

// inner finds a place of the archive in the unfinished file. Left is how much follows there.
func (l layout) inner(at int64) (inner, left int64, ok bool) {
	for _, r := range l {
		if at >= r.Start && at < r.End {
			return inner + at - r.Start, r.End - at, true
		}
		inner += r.End - r.Start
	}
	return 0, 0, false
}

func (l layout) outer(at int64) int64 {
	for _, r := range l {
		if at < r.End-r.Start {
			return r.Start + at
		}
		at -= r.End - r.Start
	}
	return l[len(l)-1].End
}

// file looks like the whole archive, but only has the wanted stretches.
type file struct {
	layout
	*os.File
}

func (f file) WriteAt(p []byte, at int64) (int, error) {
	inner, left, ok := f.inner(at)
	if !ok || left < int64(len(p)) {
		return 0, errors.New("this part of the file was not wanted")
	}
	return f.File.WriteAt(p, inner)
}

func (f file) ReadAt(p []byte, at int64) (int, error) {
	inner, left, ok := f.inner(at)
	if !ok {
		return 0, io.ErrUnexpectedEOF
	}
	short := int64(len(p)) > left
	if short {
		p = p[:left]
	}
	count, err := f.File.ReadAt(p, inner)
	if err == nil && short {
		err = io.EOF
	}
	return count, err
}

// Download gets the wanted stretches. It counts as if there was nothing between them.
type Download struct {
	*fetch.Transfer
	layout layout
	size   int64
}

// NewDownload fills in the file and the parts. Parts can be empty, or come from
// the progress of an earlier run.
func NewDownload(client *fetch.Client, options fetch.Options, plan model.Plan, target *os.File, parts []model.Part) *Download {
	d := &Download{layout: plan.Ranges, size: Size(plan)}
	options.File = file{d.layout, target}
	options.Info.Size, options.Info.Resumable = plan.Total, true
	options.Parts = nil
	if len(parts) == 0 {
		for index, r := range plan.Ranges {
			options.Parts = append(options.Parts, model.Part{ID: index, Start: r.Start, Length: r.End - r.Start})
		}
	}
	for _, part := range parts {
		part.Start = d.layout.outer(part.Start)
		options.Parts = append(options.Parts, part)
	}
	d.Transfer = fetch.NewTransfer(client, options)
	return d
}

func (d *Download) Progress() fetch.Progress {
	progress := d.Transfer.Progress()
	progress.Info.Size = d.size
	for index := range progress.Parts {
		progress.Parts[index].Start, _, _ = d.layout.inner(progress.Parts[index].Start)
	}
	return progress
}

// Unpack writes the chosen files into a folder, and checks each of them. An ISO
// file has no checksums, so there only the size can be wrong.
func Unpack(ctx context.Context, source *os.File, inside *model.Inside, folder string) error {
	unpack := unpackZIP
	switch inside.Format {
	case SevenZip:
		unpack = unpackSevenZip
	case RAR:
		unpack = unpackRAR
	case ISO:
		unpack = unpackISO
	}
	if err := unpack(ctx, source, inside.Plan, folder); err != nil {
		return err
	}
	return context.Cause(ctx)
}

func inFolder(folder, name string) string { return filepath.Join(folder, filepath.FromSlash(name)) }

// save writes one file, which has to have this size.
func save(ctx context.Context, from io.Reader, target string, size int64, modified time.Time) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return &fetch.WriteError{Err: err}
	}
	to, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return &fetch.WriteError{Err: err}
	}
	// One byte more than promised, to notice a file that never ends, and to reach the checksum.
	count, err := io.Copy(writer{to}, io.LimitReader(stopping{ctx, from}, size+1))
	closing := to.Close()
	var write *fetch.WriteError
	switch {
	case errors.As(err, &write):
		return err
	case err != nil:
		return failed(ctx, err)
	case closing != nil:
		return &fetch.WriteError{Err: closing}
	case count != size:
		return damaged{io.ErrUnexpectedEOF}
	}
	if !modified.IsZero() {
		_ = os.Chtimes(target, modified, modified)
	}
	return nil
}

// writer tells problems of the disk from those of the archive.
type writer struct{ io.Writer }

func (w writer) Write(p []byte) (int, error) {
	count, err := w.Writer.Write(p)
	if err != nil {
		err = &fetch.WriteError{Err: err}
	}
	return count, err
}

type stopping struct {
	ctx context.Context
	io.Reader
}

func (s stopping) Read(p []byte) (int, error) {
	if s.ctx.Err() != nil {
		return 0, context.Cause(s.ctx)
	}
	return s.Reader.Read(p)
}

// stoppingAt also ends the unpacking of what is only needed for something else.
type stoppingAt struct {
	ctx context.Context
	io.ReaderAt
}

func (s stoppingAt) ReadAt(p []byte, at int64) (int, error) {
	if s.ctx.Err() != nil {
		return 0, context.Cause(s.ctx)
	}
	return s.ReaderAt.ReadAt(p, at)
}

var errChecksum = errors.New("the checksum is wrong")

// damaged is a problem of the bytes in the archive.
type damaged struct{ error }

func (d damaged) Unwrap() error { return d.error }

// failed says why unpacking ended, when it was not the disk that is written to.
func failed(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	var file *fs.PathError
	if errors.As(err, &file) {
		return err
	}
	return damaged{err}
}

// Broken tells whether the bytes are at fault, so that it does not help to unpack them again.
func Broken(err error) bool {
	var broken damaged
	return errors.As(err, &broken)
}

const unpacking = ".unpacking" + disk.Suffix

// Folder is where the files of an unfinished download are unpacked.
func Folder(unfinished string) string { return strings.TrimSuffix(unfinished, disk.Suffix) + unpacking }

// IsFolder checks the name, so that a mix-up can never cost another folder.
func IsFolder(name string) bool { return strings.HasSuffix(name, unpacking) }

// Remove deletes the files that came out of the archive, and the folders that
// are empty then. What somebody else has put there stays.
func Remove(folder string, plan model.Plan) error {
	folders := []string{}
	var problem error
	for _, name := range plan.Paths {
		if err := os.Remove(filepath.Join(folder, filepath.FromSlash(name))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			problem = errors.Join(problem, err)
		}
		for above := path.Dir(name); above != "."; above = path.Dir(above) {
			folders = append(folders, above)
		}
	}
	slices.Sort(folders)
	folders = slices.Compact(folders)
	// The inner ones come first.
	for _, name := range slices.Backward(folders) {
		_ = os.Remove(filepath.Join(folder, filepath.FromSlash(name)))
	}
	_ = os.Remove(folder)
	return problem
}
