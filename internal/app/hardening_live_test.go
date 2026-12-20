package app

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func buildTestJPEGWithEXIFAndComment(t *testing.T, orientation uint16, secret string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 255, G: 100, B: 50, A: 255})
	var base bytes.Buffer
	if err := jpeg.Encode(&base, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	raw := base.Bytes()
	// Build a minimal big-endian TIFF EXIF APP1 payload containing Orientation + secret GPS/camera text.
	var tiff bytes.Buffer
	tiff.WriteString("Exif\x00\x00")
	tiff.WriteString("MM")
	_ = binary.Write(&tiff, binary.BigEndian, uint16(42))
	_ = binary.Write(&tiff, binary.BigEndian, uint32(8))
	_ = binary.Write(&tiff, binary.BigEndian, uint16(1))       // 1 IFD entry
	_ = binary.Write(&tiff, binary.BigEndian, uint16(0x0112))  // Orientation
	_ = binary.Write(&tiff, binary.BigEndian, uint16(3))       // SHORT
	_ = binary.Write(&tiff, binary.BigEndian, uint32(1))       // count=1
	_ = binary.Write(&tiff, binary.BigEndian, orientation)     // value
	_ = binary.Write(&tiff, binary.BigEndian, uint16(0))       // padding
	_ = binary.Write(&tiff, binary.BigEndian, uint32(0))       // next IFD
	tiff.WriteString(secret)                                   // simulated GPS/make payload

	var out bytes.Buffer
	out.Write(raw[:2]) // SOI
	// Insert APP1 EXIF segment
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, uint16(tiff.Len()+2))
	out.Write(tiff.Bytes())
	// Insert COM comment segment
	comment := []byte("GPS:37.7749,-122.4194")
	out.Write([]byte{0xFF, 0xFE})
	_ = binary.Write(&out, binary.BigEndian, uint16(len(comment)+2))
	out.Write(comment)
	out.Write(raw[2:])
	return out.Bytes()
}

func TestStripJPEGMetadataPreservesOrientationAndStripsGPS(t *testing.T) {
	secret := "SECRET_CAMERA_GPS_COORDS_37_122"
	src := buildTestJPEGWithEXIFAndComment(t, 6, secret)
	if !bytes.Contains(src, []byte(secret)) {
		t.Fatal("test fixture missing secret payload")
	}
	stripped, changed := stripJPEGMetadata(src)
	if !changed {
		t.Fatal("expected stripJPEGMetadata to modify JPEG")
	}
	if bytes.Contains(stripped, []byte(secret)) {
		t.Fatal("EXIF secret payload was not stripped")
	}
	if bytes.Contains(stripped, []byte("GPS:37.7749")) {
		t.Fatal("JPEG COM comment was not stripped")
	}
	// Must remain a valid JPEG image
	if _, err := jpeg.Decode(bytes.NewReader(stripped)); err != nil {
		t.Fatalf("stripped JPEG failed to decode: %v", err)
	}
	// Orientation=6 must be preserved in minimal APP1 segment
	idx := bytes.Index(stripped, []byte("Exif\x00\x00"))
	if idx < 0 {
		t.Fatal("expected minimal orientation-only EXIF APP1 segment")
	}
	if got := extractExifOrientation(stripped[idx:]); got != 6 {
		t.Fatalf("expected preserved orientation 6, got %d", got)
	}

	// Orientation=1 (normal) should not inject any APP1 segment
	normalSrc := buildTestJPEGWithEXIFAndComment(t, 1, secret)
	normalStripped, changed := stripJPEGMetadata(normalSrc)
	if !changed {
		t.Fatal("expected normal JPEG to be stripped")
	}
	if bytes.Contains(normalStripped, []byte("Exif\x00\x00")) {
		t.Fatal("expected no EXIF segment for orientation=1")
	}
}

func TestClientIPRespectsTrustProxy(t *testing.T) {
	// From a local reverse proxy peer (127.0.0.1):
	proxyReq := httptest.NewRequest(http.MethodPost, "/api/login", nil)
	proxyReq.RemoteAddr = "127.0.0.1:54321"
	proxyReq.Header.Set("X-Forwarded-For", "203.0.113.9, 10.0.0.1")
	if got := clientIPWithProxy(proxyReq, false); got != "127.0.0.1" {
		t.Fatalf("TrustProxy=false must ignore forwarded headers, got %q", got)
	}
	if got := clientIPWithProxy(proxyReq, true); got != "203.0.113.9" {
		t.Fatalf("TrustProxy=true from local proxy must use first X-Forwarded-For IP, got %q", got)
	}

	// From a public peer: even with TrustProxy=true, spoofed headers are ignored.
	publicReq := httptest.NewRequest(http.MethodPost, "/api/login", nil)
	publicReq.RemoteAddr = "198.51.100.7:54321"
	publicReq.Header.Set("X-Forwarded-For", "203.0.113.9")
	if got := clientIPWithProxy(publicReq, true); got != "198.51.100.7" {
		t.Fatalf("public peer must not spoof X-Forwarded-For, got %q", got)
	}
}

func TestCSRFTokenDeterministicAndBoundToSession(t *testing.T) {
	s := &Server{cfg: Config{EncryptionKey: bytes.Repeat([]byte{0x42}, 32)}}
	t1 := s.csrfTokenForSession("session-hash-a")
	t2 := s.csrfTokenForSession("session-hash-b")
	if t1 == "" || len(t1) != 64 {
		t.Fatalf("unexpected csrf token: %q", t1)
	}
	if t1 == t2 {
		t.Fatal("different sessions must produce distinct CSRF tokens")
	}
	if t1 != s.csrfTokenForSession("session-hash-a") {
		t.Fatal("same session must produce deterministic CSRF token")
	}
}

func TestValidateLiveVideoHeader(t *testing.T) {
	movHdr := []byte{0x00, 0x00, 0x00, 0x14, 'f', 't', 'y', 'p', 'q', 't', ' ', ' ', 0x00, 0x00, 0x00, 0x00}
	ext, mime, ok := validateLiveVideoHeader("IMG_1234.MOV", movHdr)
	if !ok || ext != "mov" || mime != "video/quicktime" {
		t.Fatalf("expected valid MOV, got ext=%q mime=%q ok=%v", ext, mime, ok)
	}
	mp4Hdr := []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0x00, 0x00, 0x02, 0x00}
	ext, mime, ok = validateLiveVideoHeader("IMG_1234.MP4", mp4Hdr)
	if !ok || ext != "mp4" || mime != "video/mp4" {
		t.Fatalf("expected valid MP4, got ext=%q mime=%q ok=%v", ext, mime, ok)
	}
	if _, _, ok := validateLiveVideoHeader("bad.mov", []byte("not-a-video-file")); ok {
		t.Fatal("fake video header should be rejected")
	}
	if _, _, ok := validateLiveVideoHeader("evil.exe", movHdr); ok {
		t.Fatal("non-video extension should be rejected")
	}
}

func TestGzipMiddlewareSelectiveCompression(t *testing.T) {
	reqAPI := httptest.NewRequest(http.MethodPost, "/api/images/list", nil)
	reqAPI.Header.Set("Accept-Encoding", "gzip")
	if !shouldGzipRequest(reqAPI) {
		t.Fatal("expected /api/ request with Accept-Encoding: gzip to be compressed")
	}
	for _, p := range []string{"/i/test.jpg", "/v/test.mov", "/t/test.jpg", "/api/skins/export"} {
		r := httptest.NewRequest(http.MethodGet, p, nil)
		r.Header.Set("Accept-Encoding", "gzip")
		if shouldGzipRequest(r) {
			t.Fatalf("path %s should not be gzipped", p)
		}
	}

	payload := strings.Repeat(`{"ok":true,"data":"hello world"}`, 20)
	rec := httptest.NewRecorder()
	gz := gzip.NewWriter(rec)
	gw := &gzipResponseWriter{ResponseWriter: rec, gz: gz}
	gw.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(gw, payload)
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected Content-Encoding: gzip, got %q", rec.Header().Get("Content-Encoding"))
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := io.ReadAll(zr)
	zr.Close()
	if err != nil || string(decoded) != payload {
		t.Fatalf("gzip decoded body mismatch: err=%v", err)
	}
}

func buildMinimalMP4() []byte {
	var buf bytes.Buffer
	// ftyp box (20 bytes)
	_ = binary.Write(&buf, binary.BigEndian, uint32(20))
	buf.WriteString("ftypmp42")
	_ = binary.Write(&buf, binary.BigEndian, uint32(0))
	buf.WriteString("isom")
	// mdat box (16 bytes)
	_ = binary.Write(&buf, binary.BigEndian, uint32(16))
	buf.WriteString("mdat")
	buf.Write([]byte{1, 2, 3, 4, 5, 6, 7, 8})
	// moov box (16 bytes)
	_ = binary.Write(&buf, binary.BigEndian, uint32(16))
	buf.WriteString("moov")
	buf.Write([]byte{0, 0, 0, 8, 'm', 'v', 'h', 'd'})
	return buf.Bytes()
}

func TestExtractAndroidMotionPhoto(t *testing.T) {
	baseJPEG := buildTestJPEGWithEXIFAndComment(t, 6, "GPS_TEST")
	mp4 := buildMinimalMP4()

	// 1. Plain JPEG must NOT be falsely detected as a Motion Photo
	if _, _, ok := extractAndroidMotionPhoto(baseJPEG); ok {
		t.Fatal("plain JPEG should not be detected as Motion Photo")
	}

	// 2. Standard Android Motion Photo (Pixel / Xiaomi / OPPO / vivo): [JPEG][MP4]
	pixelMotion := append(append([]byte{}, baseJPEG...), mp4...)
	still, video, ok := extractAndroidMotionPhoto(pixelMotion)
	if !ok {
		t.Fatal("expected standard Android Motion Photo to be detected")
	}
	if !bytes.Equal(still, baseJPEG) {
		t.Fatalf("still JPEG mismatch: got %d bytes, want %d", len(still), len(baseJPEG))
	}
	if !bytes.Equal(video, mp4) {
		t.Fatalf("extracted MP4 mismatch: got %d bytes, want %d", len(video), len(mp4))
	}
	if _, err := jpeg.Decode(bytes.NewReader(still)); err != nil {
		t.Fatalf("extracted still JPEG failed to decode: %v", err)
	}

	// 3. Samsung Motion Photo: [JPEG]MotionPhoto_Data[MP4]
	samsungMotion := append(append([]byte{}, baseJPEG...), []byte("MotionPhoto_Data")...)
	samsungMotion = append(samsungMotion, mp4...)
	still, video, ok = extractAndroidMotionPhoto(samsungMotion)
	if !ok {
		t.Fatal("expected Samsung Motion Photo to be detected")
	}
	if !bytes.Equal(still, baseJPEG) {
		t.Fatalf("Samsung still JPEG should exclude MotionPhoto_Data separator")
	}
	if !bytes.Equal(video, mp4) {
		t.Fatalf("Samsung extracted MP4 mismatch")
	}

	// 4. Combining extraction + EXIF stripping preserves Orientation=6 and strips GPS
	stripped, changed := stripJPEGMetadata(still)
	if !changed || bytes.Contains(stripped, []byte("GPS_TEST")) {
		t.Fatal("EXIF stripping after Motion Photo extraction failed")
	}
}

func TestStatsBufferAggregationAndSnapshot(t *testing.T) {
	s := &Server{}
	req1 := httptest.NewRequest(http.MethodGet, "/i/abc.jpg", nil)
	req1.Header.Set("Referer", "https://Blog.Example.com/post/1")
	s.recordImageView("id-1", req1, false)
	s.recordImageView("id-1", req1, false)

	// HEAD requests should be ignored.
	headReq := httptest.NewRequest(http.MethodHead, "/i/abc.jpg", nil)
	s.recordImageView("id-1", headReq, false)

	// Live photo view without referer -> (direct)
	liveReq := httptest.NewRequest(http.MethodGet, "/v/abc.mov", nil)
	s.recordImageView("id-1", liveReq, true)

	// Hotlink block
	badReq := httptest.NewRequest(http.MethodGet, "/i/abc.jpg", nil)
	badReq.Header.Set("Referer", "https://scraper.evil.test/page")
	s.recordHotlinkBlocked(badReq)

	snap := s.takeStatsSnapshot()
	if snap.dailyViews != 2 || snap.dailyLiveViews != 1 || snap.dailyBlocked != 1 {
		t.Fatalf("unexpected daily counters: %+v", snap)
	}
	if snap.imageViews["id-1"] != 2 {
		t.Fatalf("expected 2 views for id-1, got %d", snap.imageViews["id-1"])
	}
	if snap.refererHits["blog.example.com"] != 2 || snap.refererHits["(direct)"] != 1 {
		t.Fatalf("unexpected referer hits: %+v", snap.refererHits)
	}
	if snap.refererBlocked["scraper.evil.test"] != 1 {
		t.Fatalf("unexpected referer blocks: %+v", snap.refererBlocked)
	}
	// Buffer must be reset after taking snapshot
	if next := s.takeStatsSnapshot(); !next.empty() {
		t.Fatalf("expected empty buffer after snapshot, got %+v", next)
	}
}

func TestRecordImageViewExcludesAdminConsole(t *testing.T) {
	s := &Server{cfg: Config{PublicURL: "https://img.example.com"}}
	adminReq := httptest.NewRequest(http.MethodGet, "/i/abc.jpg", nil)
	adminReq.Header.Set("Referer", "https://img.example.com/admin/")
	s.recordImageView("id-admin", adminReq, false)

	pubReq := httptest.NewRequest(http.MethodGet, "/i/abc.jpg", nil)
	pubReq.Header.Set("Referer", "https://img.example.com/")
	s.recordImageView("id-pub", pubReq, false)

	snap := s.takeStatsSnapshot()
	if snap.dailyViews != 1 || snap.imageViews["id-admin"] != 0 || snap.imageViews["id-pub"] != 1 {
		t.Fatalf("expected admin console referer to be excluded and public gallery counted, got %+v", snap)
	}
}

func TestStreamingJPEGAndMotionPhotoSeeker(t *testing.T) {
	baseJPEG := buildTestJPEGWithEXIFAndComment(t, 6, "GPS_TEST")

	// Streaming EXIF strip must match slice EXIF strip byte-for-byte.
	wantStripped, wantChanged := stripJPEGMetadata(baseJPEG)
	var out bytes.Buffer
	written, gotChanged, err := stripJPEGMetadataStream(bytes.NewReader(baseJPEG), &out)
	if err != nil {
		t.Fatalf("stripJPEGMetadataStream failed: %v", err)
	}
	if gotChanged != wantChanged || written != int64(len(wantStripped)) || !bytes.Equal(out.Bytes(), wantStripped) {
		t.Fatalf("stream strip mismatch: changed=%v/%v len=%d/%d", gotChanged, wantChanged, written, len(wantStripped))
	}

	// Seeker Motion Photo extraction must match slice extraction on Pixel & Samsung layouts.
	mp4 := buildMinimalMP4()
	pixel := append(append([]byte{}, baseJPEG...), mp4...)
	stillEnd, mp4Start, mp4Size, ok := extractAndroidMotionPhotoSeeker(bytes.NewReader(pixel), int64(len(pixel)))
	if !ok || stillEnd != int64(len(baseJPEG)) || mp4Start != int64(len(baseJPEG)) || mp4Size != int64(len(mp4)) {
		t.Fatalf("pixel seeker split mismatch: ok=%v stillEnd=%d mp4Start=%d mp4Size=%d", ok, stillEnd, mp4Start, mp4Size)
	}

	samsung := append(append([]byte{}, baseJPEG...), []byte("MotionPhoto_Data")...)
	samsung = append(samsung, mp4...)
	stillEnd, mp4Start, mp4Size, ok = extractAndroidMotionPhotoSeeker(bytes.NewReader(samsung), int64(len(samsung)))
	if !ok || stillEnd != int64(len(baseJPEG)) || !bytes.Equal(samsung[mp4Start:mp4Start+mp4Size], mp4) {
		t.Fatalf("samsung seeker split mismatch: ok=%v stillEnd=%d mp4Start=%d mp4Size=%d", ok, stillEnd, mp4Start, mp4Size)
	}
}

func TestTOTPVerifyAndOtpAuth(t *testing.T) {
	secret, err := generateTOTPSecret()
	if err != nil || len(secret) < 16 {
		t.Fatalf("generateTOTPSecret failed: %v %q", err, secret)
	}
	now := time.Unix(1700000000, 0).UTC()
	code, err := totpCodeAt(secret, now)
	if err != nil || len(code) != 6 {
		t.Fatalf("totpCodeAt failed: %v %q", err, code)
	}
	if !verifyTOTP(secret, code, now) {
		t.Fatal("expected current TOTP code to verify")
	}
	if !verifyTOTP(secret, code, now.Add(25*time.Second)) {
		t.Fatal("expected TOTP code within 30s skew to verify")
	}
	if verifyTOTP(secret, code, now.Add(5*time.Minute)) {
		t.Fatal("expected expired TOTP code to fail")
	}
	if verifyTOTP(secret, "000000", now) && code != "000000" {
		t.Fatal("expected wrong TOTP code to fail")
	}
	uri := buildOtpAuthURI("PicDock", "admin", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/PicDock:admin?") || !strings.Contains(uri, "secret="+secret) {
		t.Fatalf("unexpected otpauth URI: %s", uri)
	}
}

func TestAdminRefererIsolationAndGzipExclusions(t *testing.T) {
	s := &Server{cfg: Config{PublicURL: "https://img.example.com"}}
	okReq := httptest.NewRequest(http.MethodPost, "/api/session", nil)
	okReq.Header.Set("Origin", "https://img.example.com")
	okReq.Header.Set("Referer", "https://img.example.com/admin/")
	if err := s.checkOrigin(okReq); err != nil {
		t.Fatalf("expected /admin/ referer to pass, got %v", err)
	}

	spaReq := httptest.NewRequest(http.MethodPost, "/api/session", nil)
	spaReq.Header.Set("Origin", "https://img.example.com")
	spaReq.Header.Set("Referer", "https://img.example.com/")
	if err := s.checkOrigin(spaReq); err == nil {
		t.Fatal("expected public SPA referer / to be rejected on admin API")
	}

	for _, p := range []string{"/api/login", "/api/session", "/api/images/batch-download"} {
		r := httptest.NewRequest(http.MethodPost, p, nil)
		r.Header.Set("Accept-Encoding", "gzip")
		if shouldGzipRequest(r) {
			t.Fatalf("expected %s to be excluded from gzip", p)
		}
	}
}

func TestValidateAvatarURL(t *testing.T) {
	if got, err := validateAvatarURL("   "); err != nil || got != "" {
		t.Fatalf("expected empty avatar to clear, got %q %v", got, err)
	}
	if got, err := validateAvatarURL("https://img.example.com/i/abc.png"); err != nil || got != "https://img.example.com/i/abc.png" {
		t.Fatalf("expected https avatar URL to pass, got %q %v", got, err)
	}
	if got, err := validateAvatarURL("/i/abc.webp"); err != nil || got != "/i/abc.webp" {
		t.Fatalf("expected /i/ avatar URL to pass, got %q %v", got, err)
	}
	// Valid 1x1 JPEG data URI
	jpg := buildTestJPEGWithEXIFAndComment(t, 1, "")
	dataURI := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpg)
	if _, err := validateAvatarURL(dataURI); err != nil {
		t.Fatalf("expected valid JPEG data URI to pass, got %v", err)
	}
	// Reject XSS / SVG / path traversal / invalid data
	for _, bad := range []string{
		"javascript:alert(1)",
		"data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=",
		"data:image/png;base64,not-a-real-png",
		"/i/../etc/passwd",
		"ftp://example.com/a.png",
	} {
		if _, err := validateAvatarURL(bad); err == nil {
			t.Fatalf("expected %q to be rejected", bad)
		}
	}
}
