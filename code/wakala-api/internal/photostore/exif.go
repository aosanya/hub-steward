package photostore

import (
	"bytes"
	"encoding/binary"
)

var exifHeader = []byte("Exif\x00\x00")

const (
	markerSOS  = 0xDA
	markerEOI  = 0xD9
	markerExif = 0xE1
)

func exifSegment(jpegBytes []byte) []byte {
	if len(jpegBytes) < 4 || jpegBytes[0] != 0xFF || jpegBytes[1] != 0xD8 {
		return nil
	}
	at := 2
	for at+4 <= len(jpegBytes) && jpegBytes[at] == 0xFF {
		marker := jpegBytes[at+1]
		if marker == markerSOS || marker == markerEOI {
			return nil
		}
		length := int(binary.BigEndian.Uint16(jpegBytes[at+2 : at+4]))
		end := at + 2 + length
		if length < 2 || end > len(jpegBytes) {
			return nil
		}
		if marker == markerExif && bytes.HasPrefix(jpegBytes[at+4:end], exifHeader) {
			return jpegBytes[at:end]
		}
		at = end
	}
	return nil
}

func withExif(jpegBytes, segment []byte) []byte {
	if len(segment) == 0 {
		return jpegBytes
	}
	out := make([]byte, 0, len(jpegBytes)+len(segment))
	out = append(out, jpegBytes[:2]...)
	out = append(out, segment...)
	return append(out, jpegBytes[2:]...)
}
