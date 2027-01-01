import tailwindcss from "@tailwindcss/vite";
import { defineConfig } from "vitest/config";

const core = "http://127.0.0.1:8080";

export default defineConfig({
  plugins: [tailwindcss()],
  build: {
    outDir: "../internal/page/dist",
    emptyOutDir: true,
    assetsInlineLimit: 0,
  },
  server: {
    proxy: {
      "/api": { target: core, ws: true },
      "/healthz": core,
    },
  },
  test: {
    include: ["src/**/*.test.ts"],
    environment: "node",
  },
});
