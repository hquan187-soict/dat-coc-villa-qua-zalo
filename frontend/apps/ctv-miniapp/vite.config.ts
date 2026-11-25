/// <reference types="vitest/config" />
import react from "@vitejs/plugin-react";
import zaloMiniApp from "zmp-vite-plugin";
import { defineConfig } from "vite";

// Zalo Mini App bundle: relative base so zmp deploy can serve it from any path.
// Only VITE_API_ORIGIN (a public URL) is read from env; no secret may live in this bundle.
// zaloMiniApp() reads app-config.json and emits the zmp-compatible asset manifest (listSyncJS/
// listAsyncJS/listCSS) that `zmp deploy --existing` requires.
export default defineConfig({
  base: "./",
  plugins: [react(), zaloMiniApp({ app: { title: "VillaSync CTV" } })],
  build: { target: "es2020", sourcemap: false },
  test: {
    environment: "happy-dom",
    include: ["src/**/*.test.{ts,tsx}"],
    restoreMocks: true,
  },
});
