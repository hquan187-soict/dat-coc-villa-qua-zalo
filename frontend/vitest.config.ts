import { defineConfig } from "vitest/config";

// Root package = src/features/* only; apps/* and packages/* run their own vitest (pnpm -r).
export default defineConfig({
  test: { include: ["src/**/*.test.ts"] },
});
