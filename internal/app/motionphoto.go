package app

import (
	"bytes"
	"encoding/binary"
)

// extractAndroidMotionPhoto detects and splits an Android Motion Photo (Google Pixel,
// Xiaomi, Samsung, OPPO, vivo, Honor, etc.) where an ISO BMFF MP4 video is appended
// after the JPEG EOI (FF D9) marker.
//
// Returns (stillJPEG, mp4Video, true) when a valid embedded video is found.
func extractAndroidMotionPhoto(data []byte) ([]byte, []byte, bool) {
	if len(data) < 64 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil, nil, false
	}
	eoiEnd := findPrimaryJPEGEOI(data)
	if eoiEnd <= 0 || eoiEnd >= len(data)-32 {
		return nil, nil, false
	}
	tail := data[eoiEnd:]
	searchFrom := 0
	for searchFrom < len(tail) {
		rel := bytes.Index(tail[searchFrom:], []byte("ftyp"))
		if rel < 0 {
			return nil, nil, false
		}
		ftypPos := searchFrom + rel
		searchFrom = ftypPos + 4
		if ftypPos < 4 {
			continue
		}
		mp4Start := eoiEnd + ftypPos - 4
		mp4 := data[mp4Start:]
		if !isValidEmbeddedMP4(mp4) {
			continue
		}
		// Still image ends at the last JPEG EOI (FF D9) at or before mp4Start.
		// For standard/Samsung Motion Photos this is eoiEnd; for UltraHDR Motion Photos
		// this preserves the appended Gain Map JPEG before the MP4.
		stillEnd := eoiEnd
		if mp4Start > eoiEnd {
			if lastEOI := bytes.LastIndex(data[eoiEnd:mp4Start], []byte{0xFF, 0xD9}); lastEOI >= 0 {
				stillEnd = eoiEnd + lastEOI + 2
			}
		}
		return data[:stillEnd], mp4, true
	}
	return nil, nil, false
}

// findPrimaryJPEGEOI walks JPEG segments from SOI (FF D8) through SOS (FF DA) and
// returns the byte offset immediately after the primary image's EOI (FF D9).
func findPrimaryJPEGEOI(data []byte) int {
	pos := 2
	n := len(data)
	for pos+1 < n {
		if data[pos] != 0xFF {
			return -1
		}
		for pos < n && data[pos] == 0xFF {
			pos++
		}
		if pos >= n {
			return -1
		}
		marker := data[pos]
		pos++
		if marker == 0xD9 { // EOI
			return pos
		}
		if marker == 0x00 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		if marker == 0xDA { // SOS: skip header then scan entropy-coded data for EOI
			if pos+2 > n {
				return -1
			}
			segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
			if segLen < 2 || pos+segLen > n {
				return -1
			}
			pos += segLen
			for pos+1 < n {
				if data[pos] != 0xFF {
					pos++
					continue
				}
				next := data[pos+1]
				if next == 0x00 { // byte-stuffed literal 0xFF
					pos += 2
					continue
				}
				if next == 0xFF { // fill bytes
					pos++
					continue
				}
				if next >= 0xD0 && next <= 0xD7 { // RST0..RST7
					pos += 2
					continue
				}
				if next == 0xD9 { // EOI
					return pos + 2
				}
				// Another marker inside/after scan (e.g. DNL or progressive SOS)
				break
			}
			continue
		}
		if pos+2 > n {
			return -1
		}
		segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if segLen < 2 || pos+segLen > n {
			return -1
		}
		pos += segLen
	}
	return -1
}

// isValidEmbeddedMP4 verifies that buf starts with a video ISO BMFF ftyp box
// and has a coherent top-level box sequence containing a moov atom.
func isValidEmbeddedMP4(buf []byte) bool {
	if len(buf) < 24 || string(buf[4:8]) != "ftyp" {
		return false
	}
	ftypSize := int64(binary.BigEndian.Uint32(buf[0:4]))
	if ftypSize < 16 || ftypSize > 1024 || ftypSize > int64(len(buf)) {
		return false
	}
	brand := string(buf[8:12])
	switch brand {
	case "mp41", "mp42", "isom", "iso2", "iso5", "iso6", "avc1", "M4V ", "qt  ", "3gp4", "3gp5", "mmp4", "dash", "hvc1":
	default:
		return false
	}
	// Walk top-level ISO BMFF boxes and require at least a moov box.
	hasMoov := false
	offset := int64(0)
	total := int64(len(buf))
	for boxes := 0; offset+8 <= total && boxes < 64; boxes++ {
		size := int64(binary.BigEndian.Uint32(buf[offset : offset+4]))
		typ := string(buf[offset+4 : offset+8])
		if size == 1 {
			if offset+16 > total {
				return false
			}
			size = int64(binary.BigEndian.Uint64(buf[offset+8 : offset+16]))
		} else if size == 0 {
			size = total - offset
		}
		if size < 8 || offset+size > total {
			return false
		}
		if typ == "moov" {
			hasMoov = true
		}
		offset += size
	}
	return hasMoov && offset == total
}
