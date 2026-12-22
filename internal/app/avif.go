package app

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"io"

	"github.com/gen2brain/avif"
)

const avifHeaderPeekBytes = 512

// isAVIFHeader reports whether header starts with an ISO BMFF ftyp box whose
// major brand or compatible brands list contains "avif" or "avis".
// This catches AVIF files with major brand "mif1"/"msf1" in addition to the
// "ftypavif" / "ftypavis" magic prefixes registered by github.com/gen2brain/avif.
func isAVIFHeader(header []byte) bool {
	if len(header) < 16 {
		return false
	}
	if string(header[4:8]) != "ftyp" {
		return false
	}
	boxSize := int(binary.BigEndian.Uint32(header[0:4]))
	if boxSize < 16 {
		return false
	}
	if boxSize > len(header) {
		boxSize = len(header)
	}
	major := string(header[8:12])
	if major == "avif" || major == "avis" {
		return true
	}
	for off := 16; off+4 <= boxSize; off += 4 {
		brand := string(header[off : off+4])
		if brand == "avif" || brand == "avis" {
			return true
		}
	}
	return false
}

// decodeImageConfig decodes image dimensions and format from r, falling back
// to github.com/gen2brain/avif for mif1/msf1-branded AVIF files that do not
// match the standard image.RegisterFormat magic prefixes.
func decodeImageConfig(r io.ReadSeeker) (image.Config, string, error) {
	cfg, format, err := image.DecodeConfig(r)
	if err == nil || !errors.Is(err, image.ErrFormat) {
		return cfg, format, err
	}
	if _, seekErr := r.Seek(0, io.SeekStart); seekErr != nil {
		return image.Config{}, "", err
	}
	hdr := make([]byte, avifHeaderPeekBytes)
	n, readErr := io.ReadFull(r, hdr)
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		return image.Config{}, "", err
	}
	if !isAVIFHeader(hdr[:n]) {
		return image.Config{}, "", err
	}
	if _, seekErr := r.Seek(0, io.SeekStart); seekErr != nil {
		return image.Config{}, "", seekErr
	}
	cfg, avifErr := avif.DecodeConfig(r)
	if avifErr != nil {
		return image.Config{}, "", avifErr
	}
	return cfg, "avif", nil
}

// decodeImage decodes an image from r, routing AVIF payloads (including
// mif1/msf1-branded AVIFs) through avif.Decode with AutoRotate enabled so
// thumbnails respect irot/imir orientation transforms.
func decodeImage(r io.Reader) (image.Image, string, error) {
	hdr := make([]byte, avifHeaderPeekBytes)
	n, err := io.ReadFull(r, hdr)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, "", err
	}
	combined := io.MultiReader(bytes.NewReader(hdr[:n]), r)
	if isAVIFHeader(hdr[:n]) {
		img, avifErr := avif.Decode(combined, avif.Options{AutoRotate: true})
		if avifErr != nil {
			return nil, "", avifErr
		}
		return img, "avif", nil
	}
	return image.Decode(combined)
}
