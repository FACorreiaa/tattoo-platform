import { fileURLToPath } from "node:url";

import { paraglideVitePlugin } from "@inlang/paraglide-js";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite-plus";

import { pageFiles } from "./pageFiles.ts";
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

/**
 * The chunks that load what they import only once they are here: a console route's (`app.tsx` or `app.<page>.tsx`
 * in src/routes), the way in to it (`login.tsx`, `auth.verify.tsx`), the two of a booking (`$slug.book.tsx` and
 * `$slug.booking.….tsx`), the privacy dialog's, what sends the intake (nearly all it imports is on the form's page
 * already), the error page's, and the parts a public page can stand without (`useChunk`). No other
 * public route's name starts so.
 */
const LEAN_CHUNK =
  /^assets\/(?:app[.-]|login-|auth\.verify-|_slug\.book(?:ing)?[.-]|PrivacyDialog-|VisitorFooter-|Offer-|GuestAsk-|CancelBooking-|SessionForm-|sendIntake-|StudioContact-|ErrorPage-)/u;

/**
 * What to preload with a chunk. Vite writes the whole list of a lazy chunk's imports into the chunk that asks for
 * it, and every route is asked for by the entry, which every public page loads: 2 KiB gzipped of console file
 * names. A lean chunk keeps only its stylesheets there (Vite loads them from this list; today the app has one, in
 * index.html). What it costs: the shared parts of a console screen, of a booking page, of the privacy dialog, of what
 * sends the intake or of a late part are found once its own chunk is here, one round trip later. The booking pages and the
 * login pay it so that the studio's page and the intake, which more people open, do not carry their lists; a first visit
 * to the booking form does not, because the server names its files in the page (`pageFiles`). The other public routes
 * and index.html preload everything.
 */
function preloadsOf(file: string, deps: string[], { hostType }: { hostType: "html" | "js" }): string[] {
  return hostType === "js" && LEAN_CHUNK.test(file) ? deps.filter((dep) => dep.endsWith(".css")) : deps;
}

export default defineConfig({
  // The router plugin must run before React's so generated routes are transformed too.
  plugins: [
    tanstackRouter({ target: "react", autoCodeSplitting: true }),
    react(),
    tailwindcss(),
    // Regenerates src/paraglide from messages/*.json on every dev, build and test run.
    paraglideVitePlugin({ ...paraglideOptions, strategy: [...paraglideOptions.strategy] }),
    pageFiles({ "/$slug/book": "src/routes/$slug.book.tsx" }),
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
    setupFiles: ["src/testing/noBeacons.ts"],
  },
});
