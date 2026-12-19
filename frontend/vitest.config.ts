import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";

export default defineConfig({
  resolve: {
    alias: {
      "~": fileURLToPath(new URL("./app", import.meta.url)),
      "@micahparks/emailauthn-web/core": fileURLToPath(
        new URL("../clients/web/src/core/index.ts", import.meta.url),
      ),
    },
  },
  test: { include: ["app/**/*.test.ts"] },
});
