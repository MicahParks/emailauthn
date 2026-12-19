import { defineConfig, devices } from "@playwright/test";

import base from "./playwright.config";
import { steadyNetwork } from "./steady-network.ts";

export default defineConfig({
  ...base,
  workers: 4,
  timeout: 120_000,
  retries: 1,
  outputDir: "test-results/docs-shots",
  projects: [
    {
      name: "shots",
      testMatch: /\.shots\.ts$/,
      use: {
        ...devices["Desktop Chrome"],
        viewport: { width: 1280, height: 900 },
        deviceScaleFactor: 1,
        locale: "en-US",
        timezoneId: "UTC",
        reducedMotion: "reduce",
        launchOptions: {
          ...steadyNetwork,
          args: ["--disable-partial-raster", "--disable-gpu-rasterization", "--disable-lcd-text"],
        },
      },
    },
  ],
});
