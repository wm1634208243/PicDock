package app

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
)

// stripJPEGMetadata losslessly strips EXIF/GPS/XMP/IPTC/Comment segments from a JPEG byte slice.
// If the original EXIF contains a non-default Orientation tag (2..8), it injects a minimal
// 38-byte orientation-only APP1 segment so portrait phone photos remain upright without leaking
// GPS coordinates, timestamps, camera model, or embedded thumbnails.
func stripJPEGMetadata(data []byte) ([]byte, bool) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return data, false
	}
	var out bytes.Buffer
	out.Grow(len(data))
	out.Write([]byte{0xFF, 0xD8})

	pos := 2
	stripped := false
	orientation := uint16(1)
	wroteOrientation := false

	for pos < len(data) {
		if data[pos] != 0xFF {
			// Unexpected non-marker byte before SOS; abort cleanly and return original bytes.
			return data, false
		}
		for pos < len(data) && data[pos] == 0xFF {
			pos++
		}
		if pos >= len(data) {
			break
		}
		marker := data[pos]
		pos++

		// Standalone markers without payload length.
		if marker == 0xD9 { // EOI
			out.Write([]byte{0xFF, marker})
			break
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			out.Write([]byte{0xFF, marker})
			continue
		}
		// Start of Scan: copy remaining entropy-coded image stream verbatim.
		if marker == 0xDA {
			if orientation >= 2 && orientation <= 8 && !wroteOrientation {
				out.Write(buildOrientationAPP1(orientation))
				wroteOrientation = true
			}
			out.Write([]byte{0xFF, 0xDA})
			out.Write(data[pos:])
			break
		}
		if pos+2 > len(data) {
			return data, false
		}
		segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(data) {
			return data, false
		}
		payload := data[pos+2 : pos+segLen]

		switch marker {
		case 0xE1: // APP1 (Exif or XMP)
			if orientation == 1 {
				if ori := extractExifOrientation(payload); ori >= 2 && ori <= 8 {
					orientation = ori
				}
			}
			stripped = true
		case 0xED, 0xFE: // APP13 (IPTC/Photoshop) and COM (Comments)
			stripped = true
		default:
			out.Write([]byte{0xFF, marker})
			out.Write(data[pos : pos+segLen])
		}
		pos += segLen
	}
	if !stripped {
		return data, false
	}
	return out.Bytes(), true
}

func extractExifOrientation(payload []byte) uint16 {
	if len(payload) < 14 || !bytes.Equal(payload[:6], []byte("Exif\x00\x00")) {
		return 1
	}
	tiff := payload[6:]
	if len(tiff) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	ifdOff := int(bo.Uint32(tiff[4:8]))
	if ifdOff < 8 || ifdOff+2 > len(tiff) {
		return 1
	}
	count := int(bo.Uint16(tiff[ifdOff : ifdOff+2]))
	entryPos := ifdOff + 2
	for i := 0; i < count; i++ {
		if entryPos+12 > len(tiff) {
			break
		}
		tag := bo.Uint16(tiff[entryPos : entryPos+2])
		typ := bo.Uint16(tiff[entryPos+2 : entryPos+4])
		cnt := bo.Uint32(tiff[entryPos+4 : entryPos+8])
		if tag == 0x0112 && typ == 3 && cnt == 1 {
			return bo.Uint16(tiff[entryPos+8 : entryPos+10])
		}
		entryPos += 12
	}
	return 1
}

// buildOrientationAPP1 constructs a minimal, spec-compliant Exif APP1 segment
// containing only TIFF tag 0x0112 (Orientation).
func buildOrientationAPP1(orientation uint16) []byte {
	// Payload: "Exif\0\0" (6) + TIFF header (8) + IFD count (2) + 1 entry (12) + next IFD (4) = 32 bytes.
	// Segment length field includes its own 2 bytes => 34 bytes (0x0022).
	buf := make([]byte, 0, 36)
	buf = append(buf, 0xFF, 0xE1, 0x00, 0x22)
	buf = append(buf, 'E', 'x', 'i', 'f', 0x00, 0x00)
	buf = append(buf, 'M', 'M', 0x00, 0x2A, 0x00, 0x00, 0x00, 0x08) // Big-endian TIFF, IFD0 at 8
	buf = append(buf, 0x00, 0x01)                                   // 1 IFD entry
	buf = append(buf, 0x01, 0x12)                                   // Tag: Orientation
	buf = append(buf, 0x00, 0x03)                                   // Type: SHORT
	buf = append(buf, 0x00, 0x00, 0x00, 0x01)                       // Count: 1
	buf = append(buf, byte(orientation>>8), byte(orientation), 0x00, 0x00)
	buf = append(buf, 0x00, 0x00, 0x00, 0x00) // Next IFD: 0
	return buf
}

// stripJPEGMetadataStream losslessly strips EXIF/GPS/XMP/IPTC/Comment segments while
// streaming from src to dst in O(64 KiB) memory. Returns (writtenBytes, changed, err).
// If changed is false, dst may contain partial bytes and the caller should use src directly.
func stripJPEGMetadataStream(src io.Reader, dst io.Writer) (int64, bool, error) {
	br := bufio.NewReaderSize(src, 64*1024)
	var soi [2]byte
	if _, err := io.ReadFull(br, soi[:]); err != nil || soi[0] != 0xFF || soi[1] != 0xD8 {
		return 0, false, nil
	}
	var written int64
	writeBytes := func(p []byte) error {
		n, err := dst.Write(p)
		written += int64(n)
		return err
	}
	if err := writeBytes(soi[:]); err != nil {
		return written, false, err
	}

	stripped := false
	orientation := uint16(1)
	wroteOrientation := false

	for {
		b, err := br.ReadByte()
		if err != nil {
			if err == io.EOF {
				break
			}
			return written, false, err
		}
		if b != 0xFF {
			return written, false, nil
		}
		var marker byte
		for {
			marker, err = br.ReadByte()
			if err != nil {
				if err == io.EOF {
					return written, stripped, nil
				}
				return written, false, err
			}
			if marker != 0xFF {
				break
			}
		}
		if marker == 0xD9 { // EOI
			if err := writeBytes([]byte{0xFF, marker}); err != nil {
				return written, false, err
			}
			break
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			if err := writeBytes([]byte{0xFF, marker}); err != nil {
				return written, false, err
			}
			continue
		}
		if marker == 0xDA { // SOS: copy remaining entropy-coded scan stream verbatim
			if orientation >= 2 && orientation <= 8 && !wroteOrientation {
				if err := writeBytes(buildOrientationAPP1(orientation)); err != nil {
					return written, false, err
				}
				wroteOrientation = true
			}
			if err := writeBytes([]byte{0xFF, 0xDA}); err != nil {
				return written, false, err
			}
			if !stripped {
				return written, false, nil
			}
			n, err := io.Copy(dst, br)
			written += n
			return written, true, err
		}
		var lenBuf [2]byte
		if _, err := io.ReadFull(br, lenBuf[:]); err != nil {
			return written, false, nil
		}
		segLen := int(binary.BigEndian.Uint16(lenBuf[:]))
		if segLen < 2 {
			return written, false, nil
		}
		payload := make([]byte, segLen-2)
		if _, err := io.ReadFull(br, payload); err != nil {
			return written, false, nil
		}
		switch marker {
		case 0xE1: // APP1 (Exif or XMP)
			if orientation == 1 {
				if ori := extractExifOrientation(payload); ori >= 2 && ori <= 8 {
					orientation = ori
				}
			}
			stripped = true
		case 0xED, 0xFE: // APP13 (IPTC/Photoshop) and COM
			stripped = true
		default:
			if err := writeBytes([]byte{0xFF, marker, lenBuf[0], lenBuf[1]}); err != nil {
				return written, false, err
			}
			if err := writeBytes(payload); err != nil {
				return written, false, err
			}
		}
	}
	return written, stripped, nil
}
