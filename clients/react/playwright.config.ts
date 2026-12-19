import { defineConfig, devices } from "@playwright/test";

import { steadyNetwork } from "../../frontend/steady-network.js";

const port = 5196;

export default defineConfig({
  testDir: "e2e",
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
    url: `http://localhost:${port}/react.html`,
    reuseExistingServer: true,
  },
});
