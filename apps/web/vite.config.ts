/// <reference types="vitest/config" />
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

/**
 * Vite config. In dev, /api is proxied to the Go server so the browser sees a single origin,
 * exactly like production where the Go binary serves both the API and this build.
 */
export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      "/api": process.env.VAULTDECK_API_URL ?? "http://localhost:8080",
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
  },
  test: {
    environment: "jsdom",
  },
});
