import { fileURLToPath } from "node:url";

import { defineConfig } from "@playwright/test";

import base from "./playwright.config.ts";

const API_PORT = 18_091;
const PORT = 18_092;
const origin = `https://localhost:${PORT}`;
const TEST_TIMEOUT_MS = 180_000;
const repoRoot = fileURLToPath(new URL("../../..", import.meta.url));
const quiet = { reuseExistingServer: false, timeout: 120_000, stdout: "ignore", stderr: "pipe" } as const;

/**
 * How fast the public pages show (`vp run web#speed`, after `vp run web#build`): the built app, served by the
 * API and over HTTP/2 as in production, on the end-to-end suite's demo studio.
 */
export default defineConfig({
  ...base,
  testMatch: "*.speed.ts",
  timeout: TEST_TIMEOUT_MS,
  use: { ...base.use, baseURL: origin, ignoreHTTPSErrors: true, trace: "off" },
  webServer: [
    {
      ...quiet,
      command: "task dev:api",
      cwd: repoRoot,
      env: {
        HTTP_ADDR: `127.0.0.1:${API_PORT}`,
        PUBLIC_BASE_URL: origin,
        WEB_DIR: fileURLToPath(new URL("dist", import.meta.url)),
      },
      url: `http://127.0.0.1:${API_PORT}/healthz`,
    },
    {
      ...quiet,
      command: `go run ./load/ingress 127.0.0.1:${PORT} http://127.0.0.1:${API_PORT}`,
      cwd: `${repoRoot}/tattoo-platform-api`,
      port: PORT,
    },
  ],
});
