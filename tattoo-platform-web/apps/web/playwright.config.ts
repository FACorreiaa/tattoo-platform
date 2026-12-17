import { fileURLToPath } from "node:url";

import { defineConfig } from "@playwright/test";

// apps/web → tattoo-platform-web → the repository root, where the Taskfile lives.
const repoRoot = fileURLToPath(new URL("../../..", import.meta.url));
const webRoot = fileURLToPath(new URL("../..", import.meta.url));
const STARTUP_TIMEOUT_MS = 120_000;
const TEST_TIMEOUT_MS = 60_000;
const EXPECT_TIMEOUT_MS = 10_000;

/**
 * The web end-to-end suite. It runs against the real API and the seeded demo studio: `globalSetup`
 * reseeds (which also clears the demo users' sign-in links, so the hourly limit never bites), and the
 * two servers start here unless they are already running. One worker: the specs share those users.
 */
export default defineConfig({
  testDir: "e2e",
  globalSetup: "./e2e/global-setup.ts",
  workers: 1,
  fullyParallel: false,
  forbidOnly: Boolean(process.env["CI"]),
  reporter: [["list"]],
  timeout: TEST_TIMEOUT_MS,
  expect: { timeout: EXPECT_TIMEOUT_MS },
  use: {
    baseURL: "http://localhost:5173",
    browserName: "chromium",
    // The phone the product is designed for first (DESIGN.md section 5).
    viewport: { width: 390, height: 844 },
    deviceScaleFactor: 3,
    isMobile: true,
    hasTouch: true,
    // A first visit follows the browser language; specs that test another locale choose it on the page.
    locale: "pt-PT",
    // Dark by default; `seriousViolations` checks every page in light as well.
    colorScheme: "dark",
    trace: "retain-on-failure",
  },
  webServer: [
    {
      command: "task dev:api",
      cwd: repoRoot,
      url: "http://localhost:8080/healthz",
      reuseExistingServer: true,
      timeout: STARTUP_TIMEOUT_MS,
      stdout: "ignore",
      stderr: "pipe",
    },
    {
      command: "vp run web#dev",
      cwd: webRoot,
      url: "http://localhost:5173",
      reuseExistingServer: true,
      timeout: STARTUP_TIMEOUT_MS,
      stdout: "ignore",
      stderr: "pipe",
    },
  ],
});
