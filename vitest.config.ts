import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";
import path from "path";

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "web/src"),
      "@features": path.resolve(__dirname, "web/src/features"),
      "@components": path.resolve(__dirname, "web/src/components"),
      "@shared": path.resolve(__dirname, "web/src/shared"),
    },
  },
  test: {
    globals: true,
    environment: "jsdom",
    include: ["web/__tests__/**/*.test.ts", "web/__tests__/**/*.test.tsx"],
    setupFiles: ["web/__tests__/setup.ts"],
  },
});
