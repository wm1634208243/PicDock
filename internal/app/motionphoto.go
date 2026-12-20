package app

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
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

// extractAndroidMotionPhotoSeeker detects an Android Motion Photo directly on an
// io.ReadSeeker without loading the file into RAM. Returns (stillEnd, mp4Start, mp4Size, ok).
func extractAndroidMotionPhotoSeeker(rs io.ReadSeeker, totalSize int64) (int64, int64, int64, bool) {
	if totalSize < 64 {
		return 0, 0, 0, false
	}
	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		return 0, 0, 0, false
	}
	eoiEnd := findPrimaryJPEGEOISeeker(rs)
	if eoiEnd <= 0 || eoiEnd >= totalSize-32 {
		return 0, 0, 0, false
	}
	// Scan tail after eoiEnd in 64 KiB overlapping chunks for "ftyp".
	const chunkSize = 64 * 1024
	buf := make([]byte, chunkSize+16)
	pos := eoiEnd
	for pos < totalSize {
		if _, err := rs.Seek(pos, io.SeekStart); err != nil {
			return 0, 0, 0, false
		}
		toRead := int64(len(buf))
		if pos+toRead > totalSize {
			toRead = totalSize - pos
		}
		n, err := io.ReadFull(rs, buf[:toRead])
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return 0, 0, 0, false
		}
		window := buf[:n]
		searchFrom := 0
		for searchFrom < len(window) {
			rel := bytes.Index(window[searchFrom:], []byte("ftyp"))
			if rel < 0 {
				break
			}
			ftypAbs := pos + int64(searchFrom+rel)
			searchFrom += rel + 4
			mp4Start := ftypAbs - 4
			if mp4Start < eoiEnd || mp4Start+24 > totalSize {
				continue
			}
			if !isValidEmbeddedMP4Seeker(rs, mp4Start, totalSize) {
				continue
			}
			stillEnd := eoiEnd
			if mp4Start > eoiEnd {
				if lastEOI := findLastEOISeeker(rs, eoiEnd, mp4Start); lastEOI > stillEnd {
					stillEnd = lastEOI
				}
			}
			return stillEnd, mp4Start, totalSize - mp4Start, true
		}
		if pos+int64(n) >= totalSize {
			break
		}
		pos += chunkSize
	}
	return 0, 0, 0, false
}

func findPrimaryJPEGEOISeeker(rs io.ReadSeeker) int64 {
	br := bufio.NewReaderSize(rs, 64*1024)
	var pos int64
	readByte := func() (byte, error) {
		b, err := br.ReadByte()
		if err == nil {
			pos++
		}
		return b, err
	}
	discard := func(n int) error {
		d, err := br.Discard(n)
		pos += int64(d)
		return err
	}
	b0, err := readByte()
	b1, err2 := readByte()
	if err != nil || err2 != nil || b0 != 0xFF || b1 != 0xD8 {
		return -1
	}
	for {
		b, err := readByte()
		if err != nil || b != 0xFF {
			return -1
		}
		var marker byte
		for {
			marker, err = readByte()
			if err != nil {
				return -1
			}
			if marker != 0xFF {
				break
			}
		}
		if marker == 0xD9 {
			return pos
		}
		if marker == 0x00 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		if marker == 0xDA {
			var lb [2]byte
			if _, err := io.ReadFull(br, lb[:]); err != nil {
				return -1
			}
			pos += 2
			segLen := int(binary.BigEndian.Uint16(lb[:]))
			if segLen < 2 || discard(segLen-2) != nil {
				return -1
			}
			for {
				c, err := readByte()
				if err != nil {
					return -1
				}
				if c != 0xFF {
					continue
				}
				for {
					next, err := readByte()
					if err != nil {
						return -1
					}
					if next == 0xFF {
						continue
					}
					if next == 0x00 || (next >= 0xD0 && next <= 0xD7) {
						break
					}
					if next == 0xD9 {
						return pos
					}
					// Another marker inside/after scan: unread 1 byte? No, handle directly by breaking to outer marker switch.
					if err := br.UnreadByte(); err != nil {
						return -1
					}
					pos--
					goto nextMarker
				}
			}
		nextMarker:
			// Push back 0xFF conceptually: read next marker directly
			m, err := readByte()
			if err != nil {
				return -1
			}
			if m == 0xD9 {
				return pos
			}
			if m == 0x00 || m == 0x01 || (m >= 0xD0 && m <= 0xD7) {
				continue
			}
			var lb2 [2]byte
			if _, err := io.ReadFull(br, lb2[:]); err != nil {
				return -1
			}
			pos += 2
			segLen2 := int(binary.BigEndian.Uint16(lb2[:]))
			if segLen2 < 2 || discard(segLen2-2) != nil {
				return -1
			}
			continue
		}
		var lb [2]byte
		if _, err := io.ReadFull(br, lb[:]); err != nil {
			return -1
		}
		pos += 2
		segLen := int(binary.BigEndian.Uint16(lb[:]))
		if segLen < 2 || discard(segLen-2) != nil {
			return -1
		}
	}
}

func isValidEmbeddedMP4Seeker(rs io.ReadSeeker, mp4Start, totalSize int64) bool {
	mp4Len := totalSize - mp4Start
	if mp4Len < 24 {
		return false
	}
	var hdr [16]byte
	if _, err := rs.Seek(mp4Start, io.SeekStart); err != nil {
		return false
	}
	if _, err := io.ReadFull(rs, hdr[:12]); err != nil {
		return false
	}
	if string(hdr[4:8]) != "ftyp" {
		return false
	}
	ftypSize := int64(binary.BigEndian.Uint32(hdr[0:4]))
	if ftypSize < 16 || ftypSize > 1024 || ftypSize > mp4Len {
		return false
	}
	switch string(hdr[8:12]) {
	case "mp41", "mp42", "isom", "iso2", "iso5", "iso6", "avc1", "M4V ", "qt  ", "3gp4", "3gp5", "mmp4", "dash", "hvc1":
	default:
		return false
	}
	hasMoov := false
	offset := int64(0)
	for boxes := 0; offset+8 <= mp4Len && boxes < 64; boxes++ {
		if _, err := rs.Seek(mp4Start+offset, io.SeekStart); err != nil {
			return false
		}
		if _, err := io.ReadFull(rs, hdr[:8]); err != nil {
			return false
		}
		size := int64(binary.BigEndian.Uint32(hdr[0:4]))
		typ := string(hdr[4:8])
		if size == 1 {
			if offset+16 > mp4Len {
				return false
			}
			if _, err := io.ReadFull(rs, hdr[8:16]); err != nil {
				return false
			}
			size = int64(binary.BigEndian.Uint64(hdr[8:16]))
		} else if size == 0 {
			size = mp4Len - offset
		}
		if size < 8 || offset+size > mp4Len {
			return false
		}
		if typ == "moov" {
			hasMoov = true
		}
		offset += size
	}
	return hasMoov && offset == mp4Len
}

func findLastEOISeeker(rs io.ReadSeeker, from, to int64) int64 {
	if to-from < 2 {
		return -1
	}
	const chunkSize = 64 * 1024
	buf := make([]byte, chunkSize+2)
	var last int64 = -1
	for pos := from; pos < to; pos += chunkSize {
		if _, err := rs.Seek(pos, io.SeekStart); err != nil {
			return last
		}
		n := to - pos
		if n > int64(len(buf)) {
			n = int64(len(buf))
		}
		got, err := io.ReadFull(rs, buf[:n])
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return last
		}
		if idx := bytes.LastIndex(buf[:got], []byte{0xFF, 0xD9}); idx >= 0 {
			last = pos + int64(idx) + 2
		}
	}
	return last
}
