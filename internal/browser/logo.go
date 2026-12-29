package browser

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/draw"
	"image/png"
)

// crop cuts the empty space around a logo and returns a data address. Tiles of
// the Start menu are mostly empty.
func crop(text []byte) string {
	config, err := png.DecodeConfig(bytes.NewReader(text))
	if err != nil || config.Width > 1024 || config.Height > 1024 {
		return ""
	}
	logo, err := png.Decode(bytes.NewReader(text))
	if err != nil {
		return ""
	}
	var used image.Rectangle
	for y := logo.Bounds().Min.Y; y < logo.Bounds().Max.Y; y++ {
		for x := logo.Bounds().Min.X; x < logo.Bounds().Max.X; x++ {
			if _, _, _, alpha := logo.At(x, y).RGBA(); alpha > 0x1000 {
				used = used.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if used.Empty() {
		return ""
	}
	size := max(used.Dx(), used.Dy())
	square := image.NewNRGBA(image.Rect(0, 0, size, size))
	place := used.Sub(used.Min).Add(image.Pt((size-used.Dx())/2, (size-used.Dy())/2))
	draw.Draw(square, place, logo, used.Min, draw.Src)
	var out bytes.Buffer
	if png.Encode(&out, square) != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(out.Bytes())
}
