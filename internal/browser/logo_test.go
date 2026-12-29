package browser

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestCropsLogos(t *testing.T) {
	tile := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	for x := 40; x < 60; x++ {
		tile.Set(x, 50, color.White)
	}
	var text bytes.Buffer
	if err := png.Encode(&text, tile); err != nil {
		t.Fatal(err)
	}
	address := crop(text.Bytes())
	logo, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(address, "data:image/png;base64,"))
	size, err := png.DecodeConfig(bytes.NewReader(logo))
	if err != nil || size.Width != 20 || size.Height != 20 {
		t.Errorf("got %v by %v, %v", size.Width, size.Height, err)
	}
	if crop([]byte("no picture")) != "" {
		t.Error("something came out of nothing")
	}
}
