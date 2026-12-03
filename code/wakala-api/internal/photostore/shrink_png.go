package photostore

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
)

func hasTransparency(img image.Image) bool {
	if known, ok := img.(interface{ Opaque() bool }); ok {
		return !known.Opaque()
	}
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0xffff {
				return true
			}
		}
	}
	return false
}

func transparentAttempt(decoded image.Image) attempt {
	bounds := decoded.Bounds()
	layered := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(layered, layered.Bounds(), decoded, bounds.Min, draw.Src)
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	return func(width, height int) ([]byte, error) {
		var out bytes.Buffer
		if err := encoder.Encode(&out, resizeKeepingAlpha(layered, width, height)); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrCannotShrink, err)
		}
		return out.Bytes(), nil
	}
}

func resizeKeepingAlpha(src *image.RGBA, width, height int) *image.RGBA {
	sourceWidth, sourceHeight := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		top, bottom := span(y, height, sourceHeight)
		for x := 0; x < width; x++ {
			left, right := span(x, width, sourceWidth)
			copy(dst.Pix[y*dst.Stride+x*4:], averageWithAlpha(src, left, right, top, bottom))
		}
	}
	return dst
}

func averageWithAlpha(src *image.RGBA, left, right, top, bottom int) []byte {
	var sum [4]int
	for y := top; y < bottom; y++ {
		row := src.Pix[y*src.Stride:]
		for x := left; x < right; x++ {
			for c := 0; c < 4; c++ {
				sum[c] += int(row[x*4+c])
			}
		}
	}
	count := (right - left) * (bottom - top)
	return []byte{byte(sum[0] / count), byte(sum[1] / count), byte(sum[2] / count), byte(sum[3] / count)}
}
