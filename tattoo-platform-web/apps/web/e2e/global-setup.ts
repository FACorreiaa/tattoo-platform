import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const repoRoot = fileURLToPath(new URL("../../../..", import.meta.url));

/**
 * Reseeds the demo studio, which also resets the seeded users' sign-in rate limit: the API allows five
 * links an hour per requester, and every spec asks from the same address.
 */
function reseed(): void {
  try {
    execFileSync("task", ["--version"], { stdio: "ignore" });
  } catch (error) {
    throw new Error(
      "The e2e suite needs `task` (go-task, https://taskfile.dev) on PATH to reseed the demo studio. Install it and run again.",
      { cause: error },
    );
  }
  execFileSync("task", ["seed"], { cwd: repoRoot, stdio: "inherit" });
}

/** Reseeds before every run. */
export default function globalSetup(): void {
  reseed();
}

export { reseed };
