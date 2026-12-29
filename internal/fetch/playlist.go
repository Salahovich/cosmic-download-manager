package fetch

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var (
	// ErrProtected means that the video is locked with DRM.
	ErrProtected = errors.New("this video is protected against copying")
	// ErrLive means that the video is still being made.
	ErrLive = errors.New("this is a live stream")
)

// Piece is one of the many small files that a stream is made of.
type Piece struct {
	URL string
	// Start and Length select a range of the file. Length 0 takes all of it.
	Start, Length int64
	// Seconds of the video in it. 0 for a header.
	Seconds float64
	// Key and IV unlock it. Nil when it is not locked.
	Key, IV []byte
}

var attribute = regexp.MustCompile(`([A-Z0-9-]+)=("[^"]*"|[^,]*)`)

func attributes(text string) map[string]string {
	found := map[string]string{}
	for _, match := range attribute.FindAllStringSubmatch(text, -1) {
		found[match[1]] = strings.Trim(match[2], `"`)
	}
	return found
}

// Playlist reads an HLS playlist of one quality.
func (c *Client) Playlist(ctx context.Context, link string, header http.Header) ([]Piece, error) {
	text, from, err := c.Get(ctx, link, header)
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(from)
	if err != nil {
		return nil, err
	}
	return pieces(text, base, func(link string) ([]byte, error) {
		key, _, err := c.Get(ctx, link, header)
		return key, err
	})
}

// pieces follows RFC 8216.
func pieces(text []byte, base *url.URL, key func(link string) ([]byte, error)) ([]Piece, error) {
	if !bytes.HasPrefix(bytes.TrimPrefix(text, []byte("\ufeff")), []byte("#EXTM3U")) {
		return nil, errors.New("this is not a playlist")
	}
	resolve := func(link string) (string, error) {
		parsed, err := base.Parse(link)
		if err != nil {
			return "", err
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return "", fmt.Errorf("a playlist leads to %s", parsed.Scheme)
		}
		if parsed.Scheme == "http" && base.Scheme == "https" {
			return "", ErrInsecure
		}
		return parsed.String(), nil
	}

	list := []Piece{}
	var next, header Piece
	var secret, iv []byte
	keys := map[string][]byte{}
	var number int64
	ended := false
	after := map[string]int64{}
	// span reads "length@start". Without a start, it goes on after the piece before.
	span := func(text, link string) (start, length int64, err error) {
		size, from, given := strings.Cut(text, "@")
		if length, err = strconv.ParseInt(size, 10, 64); err != nil || length <= 0 {
			return 0, 0, errors.New("a playlist has a broken range")
		}
		start = after[link]
		if given {
			if start, err = strconv.ParseInt(from, 10, 64); err != nil || start < 0 {
				return 0, 0, errors.New("a playlist has a broken range")
			}
		}
		after[link] = start + length
		return start, length, nil
	}

	nextRange := ""
	lines := bufio.NewScanner(bytes.NewReader(text))
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		tag, value, _ := strings.Cut(line, ":")
		switch {
		case line == "":
		case tag == "#EXT-X-STREAM-INF":
			return nil, errors.New("this playlist only lists other playlists")
		case tag == "#EXT-X-MEDIA-SEQUENCE":
			number, _ = strconv.ParseInt(value, 10, 64)
		case tag == "#EXT-X-ENDLIST":
			ended = true
		case tag == "#EXT-X-PLAYLIST-TYPE":
			ended = ended || value == "VOD"
		case tag == "#EXTINF":
			seconds, _, _ := strings.Cut(value, ",")
			next.Seconds, _ = strconv.ParseFloat(seconds, 64)
		case tag == "#EXT-X-BYTERANGE":
			nextRange = value
		case tag == "#EXT-X-KEY":
			about := attributes(value)
			secret, iv = nil, nil
			if about["METHOD"] == "NONE" {
				continue
			}
			if format := about["KEYFORMAT"]; about["METHOD"] != "AES-128" || format != "" && format != "identity" {
				return nil, ErrProtected
			}
			link, err := resolve(about["URI"])
			if err != nil {
				return nil, err
			}
			if keys[link] == nil {
				if keys[link], err = key(link); err != nil {
					return nil, err
				}
				if len(keys[link]) != 16 {
					return nil, ErrProtected
				}
			}
			secret = keys[link]
			if text := about["IV"]; text != "" {
				digits := strings.TrimPrefix(strings.ToLower(text), "0x")
				if iv, err = hex.DecodeString(fmt.Sprintf("%032s", digits)); err != nil || len(iv) != 16 {
					return nil, errors.New("a playlist has a broken key")
				}
			}
		case tag == "#EXT-X-MAP":
			about := attributes(value)
			link, err := resolve(about["URI"])
			if err != nil {
				return nil, err
			}
			header = Piece{URL: link, Key: secret, IV: iv}
			if secret != nil && iv == nil {
				return nil, errors.New("a playlist has a broken key")
			}
			if text := about["BYTERANGE"]; text != "" {
				if header.Start, header.Length, err = span(text, link); err != nil {
					return nil, err
				}
			}
		case strings.HasPrefix(line, "#"):
		default:
			link, err := resolve(line)
			if err != nil {
				return nil, err
			}
			next.URL, next.Key, next.IV = link, secret, iv
			if nextRange != "" {
				if next.Start, next.Length, err = span(nextRange, link); err != nil {
					return nil, err
				}
			}
			if secret != nil && iv == nil {
				next.IV = make([]byte, 16)
				for index := range 8 {
					next.IV[15-index] = byte(number >> (8 * index))
				}
			}
			if header.URL != "" {
				list, header = append(list, header), Piece{}
			}
			list = append(list, next)
			next, nextRange = Piece{}, ""
			number++
		}
	}
	if err := lines.Err(); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, errors.New("this playlist is empty")
	}
	if !ended {
		return nil, ErrLive
	}
	return list, nil
}
