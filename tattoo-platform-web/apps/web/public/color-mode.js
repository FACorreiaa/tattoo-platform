// Light or dark before first paint, so a dark-mode visitor never sees a white flash. Same rule as
// src/features/theme/colorMode.ts: the stored choice (tp.mode), else the system. Keep the two in step.
//
// A file and not an inline script: production's Content-Security-Policy is `script-src 'self'`, which
// blocks inline code. A plain script, not a module: a module would run after the page has painted.
{
  let mode = "system";
  try {
    mode = localStorage.getItem("tp.mode") ?? "system";
  } catch {
    // Storage blocked (private mode, a sandboxed frame): follow the system.
  }
  if (mode === "dark" || (mode !== "light" && matchMedia("(prefers-color-scheme: dark)").matches)) {
    document.documentElement.classList.add("dark");
  }
}
