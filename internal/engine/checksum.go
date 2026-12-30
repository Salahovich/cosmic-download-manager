package engine

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"log"
	"os"
	"regexp"
	"strings"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// checksumIn finds a checksum in what websites write, such as "sha256:ab12..."
// or "ab12...  file.iso". Only its length tells what kind it is.
var checksumIn = regexp.MustCompile(`(?i)\b([0-9a-f]{128}|[0-9a-f]{96}|[0-9a-f]{64}|[0-9a-f]{40}|[0-9a-f]{32})\b`)

// cleanChecksum returns "" when there is no checksum in the text.
func cleanChecksum(text string) string { return strings.ToLower(checksumIn.FindString(text)) }

var errChecksum = errors.New("This is not a checksum. Cosmic knows MD5, SHA-1, SHA-256, SHA-384 and SHA-512.")

func takeChecksum(text string) (string, error) {
	checksum := cleanChecksum(text)
	if checksum == "" && strings.TrimSpace(text) != "" {
		return "", errChecksum
	}
	return checksum, nil
}

// CheckChecksum returns an error for a text without a checksum in it.
func CheckChecksum(text string) error {
	_, err := takeChecksum(text)
	return err
}

func hasherFor(checksum string) (name string, hasher hash.Hash) {
	switch len(checksum) {
	case 32:
		return "MD5", md5.New()
	case 40:
		return "SHA-1", sha1.New()
	case 96:
		return "SHA-384", sha512.New384()
	case 128:
		return "SHA-512", sha512.New()
	}
	return "SHA-256", sha256.New()
}

// Checksum reads a finished file. With a checksum to compare, it uses the same
// kind and notes the result. Otherwise it is SHA-256.
func (e *Engine) Checksum(ctx context.Context, id, expected string) (model.Checksum, error) {
	expected, err := takeChecksum(expected)
	if err != nil {
		return model.Checksum{}, err
	}
	path, err := e.Path(id)
	if err != nil {
		return model.Checksum{}, err
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return model.Checksum{}, errors.New("A folder has no checksum.")
	}
	name, hasher := hasherFor(expected)
	value, err := sumOf(ctx, path, hasher)
	if err != nil {
		if ctx.Err() == nil {
			err = errors.New("Cosmic could not read the file: " + reason(err) + ".")
		}
		return model.Checksum{}, err
	}
	result := model.Checksum{Name: name, Value: value}
	if expected == "" {
		return result, nil
	}
	result.Verdict = verdictOf(expected == value)
	e.mu.Lock()
	if d := e.find(id); d != nil {
		d.Checksum, d.Verdict = expected, result.Verdict
		e.touch(d)
	}
	e.mu.Unlock()
	return result, e.save(id)
}

func verdictOf(same bool) string {
	if same {
		return model.Matches
	}
	return model.Differs
}

func sumOf(ctx context.Context, path string, hasher hash.Hash) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	buffer := make([]byte, 1<<20)
	for {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		count, err := file.Read(buffer)
		hasher.Write(buffer[:count])
		if err == io.EOF {
			return hex.EncodeToString(hasher.Sum(nil)), nil
		}
		if err != nil {
			return "", err
		}
	}
}

// verify compares a file that just finished with the checksum it should have,
// and has it checked for threats. Nobody hears that it is finished before that.
// Call it with the lock.
func (e *Engine) verify(d *model.Download) {
	compares := d.Checksum != "" && d.Verdict == ""
	d.Step = model.Scanning
	if compares {
		d.Step = model.Checking
	}
	e.checking++
	e.touch(d)
	id, expected := d.ID, d.Checksum
	e.running.Go(func() {
		if compares {
			if _, err := e.Checksum(e.life, id, expected); err != nil && e.life.Err() == nil {
				log.Println("could not check a file:", err)
			}
		}
		e.scan(id)
		e.mu.Lock()
		e.checking--
		if d := e.find(id); d != nil && d.Status == model.Finished {
			d.Step = ""
			// Otherwise it goes on after the next start.
			if d.Security == nil || d.Security.Rating != "" {
				e.news.ended = append(e.news.ended, *d)
			}
			e.touch(d)
		}
		loose := e.tidyGroups()
		e.nudge()
		e.mu.Unlock()
		if err := errors.Join(e.save(id), e.saveLoose(loose)); err != nil {
			log.Println("could not save a download:", err)
		}
	})
}

// unverified tells whether a finished file still has to be looked at. Call it with the lock.
func unverified(d *model.Download) bool {
	return d.Checksum != "" && d.Verdict == "" || d.Security != nil && d.Security.Rating == ""
}
