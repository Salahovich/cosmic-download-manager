package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"math"
	"math/rand/v2"
	"strings"
)

// repeated is a beginning followed by the same bytes again and again, so a large
// file needs little memory.
type repeated struct{ head, loop []byte }

func (r repeated) ReadAt(data []byte, at int64) (int, error) {
	for done := 0; done < len(data); {
		from := at + int64(done)
		if from < int64(len(r.head)) {
			done += copy(data[done:], r.head[from:])
			continue
		}
		done += copy(data[done:], r.loop[(from-int64(len(r.head)))%int64(len(r.loop)):])
	}
	return len(data), nil
}

func makeEntries() []entry {
	picture := sky(1800, 1200)
	pack := pack(picture)
	noise := repeated{loop: random(4 * megabyte)}
	song := int64(90 * megabyte)
	whole := func(name, note string, data []byte) entry {
		return entry{Name: name, Note: note, Size: int64(len(data)), body: bytes.NewReader(data)}
	}
	return []entry{
		whole("night-sky.png", "A picture. Opens when it is finished.", picture),
		whole("سماء الليل 🌌.png", "The same picture, with a name that is hard to open.", picture),
		{Name: "calm-tones.wav", Note: "Sound. Opens when it is finished.", Size: song, body: repeated{wavHead(song), tones()}},
		whole("pictures.zip", "An archive. Opens when it is finished.", pack),
		{Name: "orders.csv", Note: "A table.", Size: 24 * megabyte, body: repeated{[]byte("number,item,price\r\n"), rows()}},
		{Name: "large-system.iso", Note: "Large, to watch the connections. Only noise inside.", Size: 1024 * megabyte, body: noise},
		{Name: "holiday-video.mp4", Note: "Only noise inside, so it does not play.", Size: 300 * megabyte, body: noise},
		{Name: "report-without-size.pdf", Note: "Comes as one stream, and the server does not say its size.", Size: 20 * megabyte, body: noise, trouble: oneStream},
		{Name: "bad-line.7z", Note: "Every connection breaks after 3 MB. Cosmic still finishes it.", Size: 60 * megabyte, body: noise, trouble: drops},
		{Name: "members-only.zip", Note: "Needs the cookie of this page. Works with Download, but not with a copied link.", Size: 40 * megabyte, body: noise, trouble: members},
		{Name: "small-note.txt", Note: "Too small for Cosmic, so it stays in the browser.", Size: 40 * 1024, body: repeated{loop: []byte("A small note.\r\n")}},
		{Name: "expires.rar", Note: "Fails after a few megabytes, like a link that expired.", Size: 80 * megabyte, body: noise, trouble: breaks},
	}
}

func random(size int) []byte {
	data := make([]byte, size)
	rand.NewChaCha8([32]byte{1}).Read(data)
	return data
}

// sky draws stars over a glow.
func sky(width, height int) []byte {
	dice := rand.New(rand.NewPCG(1, 2))
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			glow := math.Exp(-math.Pow(float64(y)/float64(height)-0.55-0.12*math.Sin(float64(x)/260), 2) * 22)
			grain := dice.Float64() * 9
			shade := func(base, light float64) uint8 { return uint8(min(255, base+light*glow+grain)) }
			picture.SetRGBA(x, y, color.RGBA{shade(8, 40), shade(10, 150), shade(28, 130), 255})
		}
	}
	for range 900 {
		light := uint8(130 + dice.IntN(126))
		x, y := dice.IntN(width-1), dice.IntN(height-1)
		for _, at := range []image.Point{{x, y}, {x + 1, y}, {x, y + 1}, {x + 1, y + 1}} {
			picture.SetRGBA(at.X, at.Y, color.RGBA{light, light, 255, 255})
		}
	}
	var file bytes.Buffer
	if err := png.Encode(&file, picture); err != nil {
		log.Fatal(err)
	}
	return file.Bytes()
}

func pack(picture []byte) []byte {
	var file bytes.Buffer
	archive := zip.NewWriter(&file)
	for number := range 8 {
		w, err := archive.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("night-sky-%d.png", number+1), Method: zip.Store})
		if err == nil {
			_, err = io.Copy(w, bytes.NewReader(picture))
		}
		if err != nil {
			log.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		log.Fatal(err)
	}
	return file.Bytes()
}

const rate = 44100

func wavHead(size int64) []byte {
	var head bytes.Buffer
	head.WriteString("RIFF")
	write := func(values ...any) {
		for _, value := range values {
			// A bytes.Buffer never fails.
			_ = binary.Write(&head, binary.LittleEndian, value)
		}
	}
	write(uint32(size - 8))
	head.WriteString("WAVEfmt ")
	write(uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate*2), uint16(2), uint16(16))
	head.WriteString("data")
	write(uint32(size - 44))
	return head.Bytes()
}

// tones plays four soft chords for four seconds each.
func tones() []byte {
	chords := [][]float64{{220, 277, 330}, {185, 220, 277}, {147, 220, 294}, {165, 208, 247}}
	loop := make([]byte, 0, 16*rate*2)
	for _, chord := range chords {
		for at := range 4 * rate {
			second := float64(at) / rate
			volume := 0.2 * math.Sin(math.Pi*second/4)
			sum := 0.0
			for _, note := range chord {
				sum += math.Sin(2 * math.Pi * note * second)
			}
			loop = binary.LittleEndian.AppendUint16(loop, uint16(int16(volume*sum/3*math.MaxInt16)))
		}
	}
	return loop
}

func rows() []byte {
	var text strings.Builder
	for number := range 2000 {
		fmt.Fprintf(&text, "%d,Telescope part %d,%d.50\r\n", number+1, number%40+1, number%90+5)
	}
	return []byte(text.String())
}
