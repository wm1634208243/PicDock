package app

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"testing"

	"github.com/gen2brain/avif"
)

func buildTestAVIF(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 255) / max(w, 1)),
				G: uint8((y * 255) / max(h, 1)),
				B: 180,
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := avif.Encode(&buf, img, avif.Options{Quality: 70, Speed: 10}); err != nil {
		t.Fatalf("avif.Encode failed: %v", err)
	}
	return buf.Bytes()
}

// rewriteFtypMajorToMif1 rewrites an AVIF ftyp box so its major brand is "mif1"
// while preserving "avif" in the compatible brands list.
func rewriteFtypMajorToMif1(t *testing.T, data []byte) []byte {
	t.Helper()
	if len(data) < 20 || string(data[4:8]) != "ftyp" {
		t.Fatalf("expected ftyp box at start of AVIF")
	}
	boxSize := int(binary.BigEndian.Uint32(data[0:4]))
	if boxSize < 16 || boxSize > len(data) {
		t.Fatalf("unexpected ftyp box size %d", boxSize)
	}
	out := append([]byte(nil), data...)
	copy(out[8:12], "mif1")
	// Ensure "avif" appears in compatible brands (replace first compatible brand if absent).
	found := false
	for off := 16; off+4 <= boxSize; off += 4 {
		if string(out[off:off+4]) == "avif" {
			found = true
			break
		}
	}
	if !found && boxSize >= 20 {
		copy(out[16:20], "avif")
	}
	return out
}

func TestAVIFDecodeConfigAndDecode(t *testing.T) {
	raw := buildTestAVIF(t, 48, 32)

	// 1. Standard ftypavif
	if !isAVIFHeader(raw) {
		t.Fatal("expected isAVIFHeader to detect standard AVIF")
	}
	cfg, format, err := decodeImageConfig(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decodeImageConfig(standard AVIF) failed: %v", err)
	}
	if format != "avif" || cfg.Width != 48 || cfg.Height != 32 {
		t.Fatalf("unexpected config: format=%q %dx%d", format, cfg.Width, cfg.Height)
	}
	img, decFmt, err := decodeImage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decodeImage(standard AVIF) failed: %v", err)
	}
	if decFmt != "avif" || img.Bounds().Dx() != 48 || img.Bounds().Dy() != 32 {
		t.Fatalf("unexpected decoded image: format=%q bounds=%v", decFmt, img.Bounds())
	}

	// 2. mif1 major brand with avif compatible brand
	mif1 := rewriteFtypMajorToMif1(t, raw)
	if !isAVIFHeader(mif1) {
		t.Fatal("expected isAVIFHeader to detect mif1-branded AVIF")
	}
	cfg2, format2, err := decodeImageConfig(bytes.NewReader(mif1))
	if err != nil {
		t.Fatalf("decodeImageConfig(mif1 AVIF) failed: %v", err)
	}
	if format2 != "avif" || cfg2.Width != 48 || cfg2.Height != 32 {
		t.Fatalf("unexpected mif1 config: format=%q %dx%d", format2, cfg2.Width, cfg2.Height)
	}
	img2, decFmt2, err := decodeImage(bytes.NewReader(mif1))
	if err != nil {
		t.Fatalf("decodeImage(mif1 AVIF) failed: %v", err)
	}
	if decFmt2 != "avif" || img2.Bounds().Dx() != 48 || img2.Bounds().Dy() != 32 {
		t.Fatalf("unexpected mif1 decoded image: format=%q bounds=%v", decFmt2, img2.Bounds())
	}

	// 3. Non-AVIF ftyp (e.g. MP4) must NOT match isAVIFHeader
	mp4Hdr := []byte{0, 0, 0, 20, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 0, 0, 'm', 'p', '4', '1'}
	if isAVIFHeader(mp4Hdr) {
		t.Fatal("MP4 ftyp should not be detected as AVIF")
	}
}

func TestValidateAvatarURLAVIF(t *testing.T) {
	raw := buildTestAVIF(t, 16, 16)
	dataURI := "data:image/avif;base64," + base64.StdEncoding.EncodeToString(raw)
	if got, err := validateAvatarURL(dataURI); err != nil || got != dataURI {
		t.Fatalf("expected valid AVIF avatar data URI to pass, got err=%v", err)
	}
}
