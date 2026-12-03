package photostore

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand"
	"testing"
)

func noisyImage(width, height int, alpha uint8) *image.NRGBA {
	rng := rand.New(rand.NewSource(7))
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i] = uint8(rng.Intn(256))
		img.Pix[i+1] = uint8(rng.Intn(256))
		img.Pix[i+2] = uint8(rng.Intn(256))
		img.Pix[i+3] = alpha
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func encodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func jpegWithExif(t *testing.T, jpegBytes []byte, payload []byte) []byte {
	t.Helper()
	body := append([]byte("Exif\x00\x00"), payload...)
	segment := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(segment[2:], uint16(len(body)+2))
	segment = append(segment, body...)
	out := append([]byte{}, jpegBytes[:2]...)
	out = append(out, segment...)
	return append(out, jpegBytes[2:]...)
}

func decodeSize(t *testing.T, data []byte) (string, image.Image) {
	t.Helper()
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("result is not an image: %v", err)
	}
	return format, img
}

func isNearWhite(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r>>8 > 235 && g>>8 > 235 && b>>8 > 235
}

func timeAndPlacePayload() []byte {
	var t bytes.Buffer
	le := binary.LittleEndian
	put := func(v any) { _ = binary.Write(&t, le, v) }
	t.WriteString("II")
	put(uint16(42))
	put(uint32(8))
	entry := func(tag, kind uint16, count, value uint32) {
		put(tag)
		put(kind)
		put(count)
		put(value)
	}
	put(uint16(2))
	entry(0x8769, 4, 1, 38)
	entry(0x8825, 4, 1, 56)
	put(uint32(0))
	put(uint16(1))
	entry(0x9003, 2, 20, 0)
	put(uint32(0))
	put(uint16(2))
	entry(0x0002, 5, 3, 0)
	entry(0x0004, 5, 3, 0)
	put(uint32(0))
	return t.Bytes()
}
