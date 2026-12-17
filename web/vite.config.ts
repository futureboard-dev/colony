import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  // The build is committed there and embedded into the colony binary.
  build: { outDir: "../pkg/server/dist", emptyOutDir: true },
  server: {
    // Same host name as colony serve, so its token cookie is sent here too.
    host: "127.0.0.1",
    proxy: { "/api": "http://127.0.0.1:7777" },
  },
  test: {
    environment: "jsdom",
    setupFiles: "src/test/setup.ts",
    css: true, // otherwise the style tests read empty files
  },
});
