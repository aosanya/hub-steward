package photostore

import (
	"bytes"
	"errors"
	"image/jpeg"
	"math"
	"testing"
)

func TestAPhotoWithinTheLimitIsReturnedUntouched(t *testing.T) {
	data := encodeJPEG(t, noisyImage(40, 30, 255))
	got, err := Shrink(data, len(data))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("a photo at the limit was changed: %d bytes became %d", len(data), len(got))
	}
}

func TestAPhotoOverTheLimitIsShrunkToFitAndStaysAnImage(t *testing.T) {
	data := encodePNG(t, noisyImage(800, 600, 255))
	limit := 100 * 1024
	if len(data) <= limit {
		t.Fatalf("fixture is %d bytes, not over %d", len(data), limit)
	}
	got, err := Shrink(data, limit)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > limit {
		t.Fatalf("shrunk photo is %d bytes, over %d", len(got), limit)
	}
	format, img := decodeSize(t, got)
	if format != "jpeg" {
		t.Fatalf("format = %q, want jpeg", format)
	}
	ratio := float64(img.Bounds().Dx()) / float64(img.Bounds().Dy())
	if math.Abs(ratio-800.0/600.0) > 0.03 {
		t.Fatalf("shape changed: %v", img.Bounds())
	}
	if img.Bounds().Dx() >= 800 {
		t.Fatalf("width %d was not scaled down", img.Bounds().Dx())
	}
}

func TestAPhotoOverFiveMebibytesIsShrunkToFitFiveMebibytes(t *testing.T) {
	data := encodePNG(t, noisyImage(1600, 1200, 255))
	if len(data) <= MaxBytes {
		t.Fatalf("fixture is %d bytes, not over %d", len(data), MaxBytes)
	}
	got, err := Shrink(data, MaxBytes)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > MaxBytes {
		t.Fatalf("shrunk photo is %d bytes, over %d", len(got), MaxBytes)
	}
	if _, err := jpeg.Decode(bytes.NewReader(got)); err != nil {
		t.Fatalf("result is not a jpeg: %v", err)
	}
}

func TestAShrunkJpegKeepsItsExifSegment(t *testing.T) {
	marker := []byte("taken-at-and-place")
	data := jpegWithExif(t, encodeJPEG(t, noisyImage(400, 300, 255)), marker)
	got, err := Shrink(data, 20*1024)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 20*1024 {
		t.Fatalf("shrunk photo is %d bytes", len(got))
	}
	if !bytes.Contains(got, marker) {
		t.Fatal("the exif segment was dropped by the shrink")
	}
	if _, err := jpeg.Decode(bytes.NewReader(got)); err != nil {
		t.Fatalf("result is not a jpeg: %v", err)
	}
}

func TestATransparentPictureIsFlattenedOnWhite(t *testing.T) {
	data := encodePNG(t, noisyImage(300, 300, 0))
	got, err := Shrink(data, 2*1024)
	if err != nil {
		t.Fatal(err)
	}
	_, img := decodeSize(t, got)
	if c := img.At(img.Bounds().Dx()/2, img.Bounds().Dy()/2); !isNearWhite(c) {
		t.Fatalf("a transparent pixel became %v, want white", c)
	}
}

func TestAFileThatIsNotAnImageIsReportedAndNeverJudged(t *testing.T) {
	data := bytes.Repeat([]byte("not a picture "), 2000)
	_, err := Shrink(data, 1024)
	if !errors.Is(err, ErrCannotShrink) {
		t.Fatalf("err = %v, want ErrCannotShrink", err)
	}
}

func TestAShrinkThatCannotFitIsReportedNotLooped(t *testing.T) {
	data := encodePNG(t, noisyImage(200, 200, 255))
	_, err := Shrink(data, 10)
	if !errors.Is(err, ErrCannotShrink) {
		t.Fatalf("err = %v, want ErrCannotShrink", err)
	}
}
