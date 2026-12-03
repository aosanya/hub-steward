package photostore

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"math"

	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"
)

const (
	MaxBytes       = mwanachamafiles.MaxStoredBytes
	firstQuality   = 85
	scaleStep      = 0.85
	firstScaleBias = 0.9
	smallestSide   = 8
)

var ErrCannotShrink = errors.New("photostore: the file cannot be shrunk to fit")

func Shrink(data []byte, limit int) ([]byte, error) {
	if len(data) <= limit {
		return data, nil
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCannotShrink, err)
	}
	flat := onWhite(decoded)
	exif := exifSegment(data)
	scale := math.Sqrt(float64(limit)/float64(len(data))) * firstScaleBias
	for {
		width := int(float64(flat.Bounds().Dx()) * scale)
		height := int(float64(flat.Bounds().Dy()) * scale)
		if width < smallestSide || height < smallestSide {
			return nil, fmt.Errorf("%w: %d bytes do not fit %d", ErrCannotShrink, len(data), limit)
		}
		out, err := encode(resize(flat, width, height), exif)
		if err != nil {
			return nil, err
		}
		if len(out) <= limit {
			return out, nil
		}
		scale *= scaleStep
	}
}

func onWhite(src image.Image) *image.RGBA {
	bounds := src.Bounds()
	canvas := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(canvas, canvas.Bounds(), src, bounds.Min, draw.Over)
	return canvas
}

func encode(img *image.RGBA, exif []byte) ([]byte, error) {
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: firstQuality}); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCannotShrink, err)
	}
	return withExif(out.Bytes(), exif), nil
}
