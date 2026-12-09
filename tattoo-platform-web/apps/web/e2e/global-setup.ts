import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const repoRoot = fileURLToPath(new URL("../../../..", import.meta.url));

/** Reseeds the demo studio before every run, which also resets the demo users' sign-in rate limit. */
export default function globalSetup(): void {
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
