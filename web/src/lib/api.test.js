import { describe, expect, it } from "vitest";
import { convertToWebP, isMotionPhotoJPEG } from "./api.js";

function buildFakeMotionJPEG(withMP4) {
  // Minimal valid JPEG SOI -> SOS -> EOI
  const jpeg = new Uint8Array([
    0xff, 0xd8, // SOI
    0xff, 0xda, 0x00, 0x04, 0x00, 0x00, // SOS
    0x11, 0x22, 0x33, 0x44, // entropy data
    0xff, 0xd9, // EOI
  ]);
  if (!withMP4) {
    // Pad to >64 bytes so size check passes
    const padded = new Uint8Array(80);
    padded.set(jpeg, 0);
    return new File([padded], "still.jpg", { type: "image/jpeg" });
  }
  const mp4 = new Uint8Array(40);
  // box size = 20, type = "ftyp", brand = "mp42"
  mp4.set([0x00, 0x00, 0x00, 0x14, 0x66, 0x74, 0x79, 0x70, 0x6d, 0x70, 0x34, 0x32], 0);
  const combined = new Uint8Array(jpeg.length + mp4.length + 32);
  combined.set(jpeg, 0);
  combined.set(mp4, jpeg.length);
  return new File([combined], "PXL_motion.jpg", { type: "image/jpeg" });
}

describe("Motion Photo WebP preservation", () => {
  it("detects Android Motion Photo JPEG and skips WebP conversion", async () => {
    const motion = buildFakeMotionJPEG(true);
    expect(await isMotionPhotoJPEG(motion)).toBe(true);
    const result = await convertToWebP(motion, 0.8);
    expect(result).toBe(motion);
  });

  it("does not flag plain JPEG as Motion Photo", async () => {
    const plain = buildFakeMotionJPEG(false);
    expect(await isMotionPhotoJPEG(plain)).toBe(false);
  });
});
