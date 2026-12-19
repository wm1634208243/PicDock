import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";

export default defineConfig({
  base: "/admin/",
  plugins: [vue()],
  build: { outDir: "../internal/web/assets", emptyOutDir: true },
  server: {
    proxy: {
      "/api": "http://127.0.0.1:8080",
      "/i": "http://127.0.0.1:8080",
      "/t": "http://127.0.0.1:8080",
      "/theme-assets": "http://127.0.0.1:8080",
    },
  },
  test: { environment: "jsdom" },
});
