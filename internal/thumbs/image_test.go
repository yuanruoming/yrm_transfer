package thumbs

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

// Phones store photos sideways and note how to turn them.
func TestMakeTurnsUpright(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 200))
	for y := range 200 {
		for x := range 400 {
			img.SetRGBA(x, y, color.RGBA{uint8(x / 2), 0, 0, 255})
		}
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, img, nil)
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0}
	seg := append([]byte("Exif\x00\x00"), tiff...)
	turned := binary.BigEndian.AppendUint16([]byte{0xFF, 0xD8, 0xFF, 0xE1}, uint16(len(seg)+2))
	turned = append(append(turned, seg...), buf.Bytes()[2:]...)

	out, err := Make(bytes.NewReader(turned))
	if err != nil {
		t.Fatal(err)
	}
	small, _, err := image.Decode(bytes.NewReader(out))
	if err != nil || small.Bounds().Dx() != 120 || small.Bounds().Dy() != 240 {
		t.Fatalf("%v %v", err, small.Bounds())
	}
	top, _, _, _ := small.At(60, 5).RGBA()
	bottom, _, _, _ := small.At(60, 235).RGBA()
	if top >= bottom {
		t.Error("turned the wrong way")
	}
	if _, err := Make(bytes.NewReader([]byte("not a picture"))); err == nil {
		t.Error("no error for other data")
	}
}
