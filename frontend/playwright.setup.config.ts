import { defineConfig, devices } from "@playwright/test";

import { steadyNetwork } from "./steady-network.ts";

export const ORIGIN = "http://127.0.0.1:3650";

const SHOTS = /shots\.spec\.ts$/;
const shots = Boolean(process.env.SHOTS_DIR);

export default defineConfig({
  testDir: "setup-e2e",
  outputDir: "test-results/setup",
  testMatch: shots ? SHOTS : undefined,
  testIgnore: shots ? [] : SHOTS,
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  reporter: "list",
  use: {
    baseURL: ORIGIN,
    trace: "retain-on-failure",
    launchOptions: steadyNetwork,
  },
  projects: [{ name: "setup-ui", use: { ...devices["Desktop Chrome"] } }],
  webServer: {
    command: "go run ./setup-e2e/server",
    url: `${ORIGIN}/api/healthz`,
    reuseExistingServer: true,
  },
});
