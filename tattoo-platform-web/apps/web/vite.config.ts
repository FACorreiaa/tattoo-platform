import { fileURLToPath } from "node:url";

import { paraglideVitePlugin } from "@inlang/paraglide-js";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite-plus";

import { paraglideOptions } from "./paraglide.options.ts";

const apiTarget = process.env["TP_API_URL"] ?? "http://localhost:8080";
// The theme in index.html's <html data-theme="%VITE_THEME%">: Studio Ink unless the shell says otherwise
// (`VITE_THEME=cyberpunk vp dev`). Production sets it per deployment with WEB_THEME, which the server
// writes over this attribute at boot.
process.env["VITE_THEME"] ??= "studio-ink";

// Same-origin `/api` in dev, as in production behind one origin: no CORS, and the session cookie
// is first-party. The API's own paths have no prefix, so `/api/healthz` reaches `/healthz`.
const apiProxy = {
  "^/api(?:/|$)": {
    target: apiTarget,
    rewrite: (path: string): string => path.replace(/^\/api/u, "") || "/",
  },
  // A client's personal link, `/c/<token>`, is answered by the API as it is (no `/api` prefix).
  "^/c/": { target: apiTarget },
};

/** The chunk of a console route: `app.tsx` or `app.<page>.tsx` in src/routes. No public route's name starts so. */
const CONSOLE_CHUNK = /^assets\/app[.-]/u;

/**
 * What to preload with a chunk. Every route is imported by the entry, so Vite writes each one's whole list of
 * imports into the entry that every public page loads: 2 KiB gzipped of console file names. A console route
 * keeps only its stylesheets there (Vite loads them from this list; today the app has one, in index.html).
 * What it costs: the first visit to a console screen finds the screen's shared parts once its own chunk is
 * here, one round trip later. Public routes, the login and index.html preload everything as before.
 */
function preloadsOf(file: string, deps: string[], { hostType }: { hostType: "html" | "js" }): string[] {
  return hostType === "js" && CONSOLE_CHUNK.test(file) ? deps.filter((dep) => dep.endsWith(".css")) : deps;
}

export default defineConfig({
  // The router plugin must run before React's so generated routes are transformed too.
  plugins: [
    tanstackRouter({ target: "react", autoCodeSplitting: true }),
    react(),
    tailwindcss(),
    // Regenerates src/paraglide from messages/*.json on every dev, build and test run.
    paraglideVitePlugin({ ...paraglideOptions, strategy: [...paraglideOptions.strategy] }),
  ],
  resolve: {
    alias: { "@": fileURLToPath(new URL("src", import.meta.url)) },
  },
  // tools/check-bundle.ts reads the manifest to size each route's first load. Every target browser
  // supports <link rel="modulepreload"> natively, so Vite's polyfill is dead weight on the public page.
  build: { manifest: true, modulePreload: { polyfill: false, resolveDependencies: preloadsOf } },
  server: { proxy: apiProxy },
  preview: { proxy: apiProxy },
  test: {
    name: "web",
    environment: "happy-dom",
    include: ["src/**/*.test.{ts,tsx}"],
  },
});
