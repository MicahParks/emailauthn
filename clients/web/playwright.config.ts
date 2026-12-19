import { defineConfig, devices } from "@playwright/test";

import { steadyNetwork } from "../../frontend/steady-network.js";

export const port = 5196;

export default defineConfig({
  testDir: "e2e",
  testIgnore: /shots\.spec\.ts$/,
  fullyParallel: true,
  forbidOnly: !!process.env["CI"],
  reporter: "list",
  use: {
    baseURL: `http://localhost:${port}`,
    trace: "retain-on-failure",
    launchOptions: steadyNetwork,
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: {
    command: "node scripts/serve.mjs",
    url: `http://localhost:${port}`,
    reuseExistingServer: true,
  },
});
