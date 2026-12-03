package photostore

import "image"

func resize(src *image.RGBA, width, height int) *image.RGBA {
	sourceWidth, sourceHeight := src.Bounds().Dx(), src.Bounds().Dy()
	if width == sourceWidth && height == sourceHeight {
		return src
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		top, bottom := span(y, height, sourceHeight)
		for x := 0; x < width; x++ {
			left, right := span(x, width, sourceWidth)
			copy(dst.Pix[y*dst.Stride+x*4:], average(src, left, right, top, bottom))
		}
	}
	return dst
}

func span(index, size, sourceSize int) (int, int) {
	from := index * sourceSize / size
	to := (index + 1) * sourceSize / size
	if to <= from {
		to = from + 1
	}
	return from, to
}

func average(src *image.RGBA, left, right, top, bottom int) []byte {
	var sum [3]int
	for y := top; y < bottom; y++ {
		row := src.Pix[y*src.Stride:]
		for x := left; x < right; x++ {
			sum[0] += int(row[x*4])
			sum[1] += int(row[x*4+1])
			sum[2] += int(row[x*4+2])
		}
	}
	count := (right - left) * (bottom - top)
	return []byte{byte(sum[0] / count), byte(sum[1] / count), byte(sum[2] / count), 255}
}
