import { defineConfig, devices } from "@playwright/test";

import { steadyNetwork } from "./steady-network.ts";

export default defineConfig({
  testDir: "e2e",
  outputDir: "test-results/app",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  reporter: "list",
  use: {
    baseURL: "http://localhost:5176",
    trace: "retain-on-failure",
    launchOptions: steadyNetwork,
  },
  projects: [
    { name: "setup", testMatch: /setup\.ts$/ },
    {
      name: "chromium",
      use: { ...devices["Desktop Chrome"] },
      dependencies: ["setup"],
      testIgnore: /build\.spec\.ts$/,
    },
    {
      name: "build",
      use: {
        ...devices["Desktop Chrome"],
        baseURL: "http://localhost:8083",
        javaScriptEnabled: false,
      },
      testMatch: /build\.spec\.ts$/,
    },
  ],
  webServer: {
    command: "npm run dev",
    url: "http://localhost:5176",
    reuseExistingServer: true,
  },
});
