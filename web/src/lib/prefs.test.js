import { describe, expect, test } from "vitest";
import {
  DEFAULT_GALLERY_PAGE_SIZE,
  normalizeGalleryPageSize,
} from "./prefs.js";

describe("gallery page size prefs", () => {
  test("keeps the selector options and falls back to 24", () => {
    expect(normalizeGalleryPageSize(12)).toBe(12);
    expect(normalizeGalleryPageSize("48")).toBe(48);
    expect(normalizeGalleryPageSize(96)).toBe(96);
    expect(normalizeGalleryPageSize(0)).toBe(DEFAULT_GALLERY_PAGE_SIZE);
    expect(normalizeGalleryPageSize(200)).toBe(DEFAULT_GALLERY_PAGE_SIZE);
    expect(normalizeGalleryPageSize("nope")).toBe(DEFAULT_GALLERY_PAGE_SIZE);
  });
});
