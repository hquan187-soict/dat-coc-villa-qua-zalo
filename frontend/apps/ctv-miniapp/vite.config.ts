/// <reference types="vitest/config" />
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// Zalo Mini App bundle: relative base so zmp deploy can serve it from any path.
// Only VITE_API_ORIGIN (a public URL) is read from env; no secret may live in this bundle.
export default defineConfig({
  base: "./",
  plugins: [react()],
  build: { target: "es2020", sourcemap: false },
  test: {
    environment: "happy-dom",
    include: ["src/**/*.test.{ts,tsx}"],
    restoreMocks: true,
  },
});
