import { describe, expect, test } from "vitest";
import config from "./vite.config.js";

describe("Vite development proxy", () => {
  test("forwards API, image, and thumbnail paths to the Go server", () => {
    expect(config.server.proxy).toEqual({
      "/api": "http://127.0.0.1:8080",
      "/i": "http://127.0.0.1:8080",
      "/t": "http://127.0.0.1:8080",
      "/theme-assets": "http://127.0.0.1:8080",
    });
  });
});
