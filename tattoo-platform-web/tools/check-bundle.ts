import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { gzipSync } from "node:zlib";

// Run with `node tools/check-bundle.ts` after `vp run -r build`. Exits 1 if a gated route's first-load
// JavaScript, gzipped, is over its budget. Sizes are KiB (1024 bytes) of gzip at the default level.
//
// First load of a route = the entry chunk, the route's lazy chunks and everything they import
// statically, followed through the Vite manifest. Dynamic imports are not followed: they load later.

/**
 * Public pages (`/` root + `/$slug`). The spec's target is 90 KiB, but React and TanStack Router alone
 * measure 91.5 KiB, so the gate is the measured first load rounded up to the next 5 KiB (Phase 0
 * plan, Task 10 and 13 rulings). Raised from 100 to 102 KiB in Phase 1b (standing ruling C25): every
 * route adds its stub to the shared entry, and the campaign and unsubscribe routes crossed 100. Raised
 * to 115 KiB by the shadcn decision (PR B, the owner's "measure, then raise in its own commit"): the
 * studio footer's language and appearance pickers are shadcn's native-select, whose `cn` brings
 * tailwind-merge (about 10 KiB) into the shared entry. Measured 111.4, rounded up to the next 5. Every
 * shadcn component on a public page needs it. Lower it as the stack allows; never raise it again
 * without a decision. Phase 2a, Task 8: 113.1 with the hero, bio, links and guest spots; the gallery and
 * its "Ver mais" button are a lazy chunk fetched after the hero, outside this first load.
 * Owner decision 2026-12-20: measured 114.7 after Phase 2d; raised to 120 so Phase 2b's routes have room.
 */
const PUBLIC_BUDGET_KIB = 120;
/** The console's first load: the `/app` layout and its index page. */
const CONSOLE_BUDGET_KIB = 200;
/**
 * The unsubscribe page, `/u/$token`: public, reached from every campaign email. Gated at 130 KiB in
 * Phase 1b, when it carried a React Aria button (125.0 measured). With the shadcn button it measures
 * 115.7, so the gate is lowered to the next 5 KiB.
 */
const UNSUBSCRIBE_BUDGET_KIB = 120;
/**
 * A studio's post page, `/$slug/p/$postId`: public, opened from the gallery and shared on its own.
 * Phase 2a gates it at its measured first load (112.7 KiB, Task 8) rounded up to the next 5 KiB
 * (ruling C25).
 * Owner decision 2026-12-20: measured 114.7 after Phase 2d; raised to 120 so Phase 2b's routes have room.
 */
const POST_BUDGET_KIB = 120;
/**
 * The poll page, `/$slug/poll/$pollId`: public, opened from an Instagram story. Reported in Phase 2d
 * (ruling R5), gated at 135 KiB (measured 132.1). Owner decision 2026-12-20.
 */
const POLL_BUDGET_KIB = 135;
/**
 * The intake form, `/$slug/intake`: public, opened from the studio page and from Instagram. Gated at its
 * measured first load, rounded up to the next 5 KiB (Phase 2b ruling 18): 158.5 with the style step, whose
 * pictures come in a chunk of their own.
 */
const INTAKE_BUDGET_KIB = 160;
/**
 * The booking form, `/$slug/book`: public, opened from the studio page. Phase 2c gates it at its measured first
 * load (149.0) rounded up to the next 5 KiB.
 */
const BOOK_BUDGET_KIB = 150;
/** A booking's private page, `/$slug/booking/$token`: public, opened from an email. As above: 129.0. */
const BOOKING_BUDGET_KIB = 130;
const BYTES_PER_KIB = 1024;

interface Chunk {
  file: string;
  src?: string;
  isEntry?: boolean;
  imports?: string[];
}

type Manifest = Record<string, Chunk>;

interface Route {
  name: string;
  /** Route source files, relative to apps/web, whose chunks load on first visit. */
  sources: string[];
  budgetKiB: number | undefined;
}

const ROUTES: Route[] = [
  { name: "/$slug (public)", sources: ["src/routes/$slug.index.tsx"], budgetKiB: PUBLIC_BUDGET_KIB },
  { name: "/$slug/p/$postId (public)", sources: ["src/routes/$slug.p.$postId.tsx"], budgetKiB: POST_BUDGET_KIB },
  {
    name: "/app (console)",
    sources: ["src/routes/app.tsx", "src/routes/app.index.tsx"],
    budgetKiB: CONSOLE_BUDGET_KIB,
  },
  { name: "/u/$token (public)", sources: ["src/routes/u.$token.tsx"], budgetKiB: UNSUBSCRIBE_BUDGET_KIB },
  // Reported, not gated: the plan gates the public studio page and the console; the unsubscribe
  // page is gated above because every campaign email links to it.
  { name: "/login", sources: ["src/routes/login.tsx"], budgetKiB: undefined },
  { name: "/auth/verify", sources: ["src/routes/auth.verify.tsx"], budgetKiB: undefined },
  { name: "/$slug/poll/$pollId (public)", sources: ["src/routes/$slug.poll.$pollId.tsx"], budgetKiB: POLL_BUDGET_KIB },
  { name: "/$slug/intake (public)", sources: ["src/routes/$slug.intake.tsx"], budgetKiB: INTAKE_BUDGET_KIB },
  { name: "/$slug/book (public)", sources: ["src/routes/$slug.book.tsx"], budgetKiB: BOOK_BUDGET_KIB },
  {
    name: "/$slug/booking/$token (public)",
    sources: ["src/routes/$slug.booking.$token.index.tsx"],
    budgetKiB: BOOKING_BUDGET_KIB,
  },
];

const distDirectory = new URL("../apps/web/dist/", import.meta.url);
const manifestPath = fileURLToPath(new URL(".vite/manifest.json", distDirectory));

if (!existsSync(manifestPath)) {
  console.error(`No Vite manifest at ${manifestPath}. Run \`vp run -r build\` first.`);
  process.exit(1);
}

function isManifest(value: unknown): value is Manifest {
  return (
    typeof value === "object" &&
    value !== null &&
    !Array.isArray(value) &&
    Object.values(value).every((chunk: unknown) => typeof chunk === "object" && chunk !== null && "file" in chunk)
  );
}

const parsedManifest: unknown = JSON.parse(readFileSync(manifestPath, "utf8"));
if (!isManifest(parsedManifest)) {
  throw new TypeError(`${manifestPath} is not a Vite manifest`);
}
const manifest = parsedManifest;
const gzipCache = new Map<string, number>();

function gzippedBytes(file: string): number {
  const cached = gzipCache.get(file);
  if (cached !== undefined) {
    return cached;
  }
  const path = fileURLToPath(new URL(file, distDirectory));
  const size = gzipSync(readFileSync(path)).length;
  gzipCache.set(file, size);
  return size;
}

/** Manifest keys for a source file; the router plugin splits a route into keys such as `…?tsr-split=component`. */
function keysFor(source: string): string[] {
  const keys = Object.keys(manifest).filter((key) => key.split("?")[0] === source);
  if (keys.length === 0) {
    throw new Error(`${source} is not in the manifest; was the route renamed? Update ROUTES in tools/check-bundle.ts.`);
  }
  return keys;
}

/** The chunk keys loaded with `starts`, following static imports only. */
function staticClosure(starts: string[]): Set<string> {
  const seen = new Set<string>();
  const pending = [...starts];
  while (pending.length > 0) {
    const key = pending.pop();
    if (key !== undefined && !seen.has(key)) {
      seen.add(key);
      pending.push(...(manifest[key]?.imports ?? []));
    }
  }
  return seen;
}

const entryKeys = Object.keys(manifest).filter((key) => manifest[key]?.isEntry === true);
if (entryKeys.length !== 1) {
  throw new Error(`expected one entry chunk in the manifest, found ${entryKeys.length}`);
}

function kib(bytes: number): string {
  return (bytes / BYTES_PER_KIB).toFixed(1);
}

const breaches: string[] = [];
const rows = ROUTES.map((route) => {
  const chunks = staticClosure([...entryKeys, ...route.sources.flatMap((source) => keysFor(source))]);
  const files = [...chunks].map((key) => manifest[key]?.file ?? key).filter((file) => file.endsWith(".js"));
  const bytes = files.reduce((total, file) => total + gzippedBytes(file), 0);
  const over = route.budgetKiB !== undefined && bytes > route.budgetKiB * BYTES_PER_KIB;
  if (over) {
    breaches.push(`${route.name}: ${kib(bytes)} KiB > ${route.budgetKiB} KiB`);
  }
  let status = "report";
  if (route.budgetKiB !== undefined) {
    status = over ? "OVER" : "ok";
  }
  return {
    route: route.name,
    "gzip KiB": kib(bytes),
    "budget KiB": route.budgetKiB ?? "-",
    status,
    chunks: files.length,
  };
});

/**
 * The build's list for the server (`pageFiles` in apps/web/pageFiles.ts) names what a first visit to the page loads, all
 * of it and nothing else. When it does not, the page still works, only slower, and nothing else would say so.
 */
function checkPageFiles(): void {
  const path = fileURLToPath(new URL("page-files.json", distDirectory));
  const listed: unknown = existsSync(path) ? JSON.parse(readFileSync(path, "utf8")) : {};
  const always = staticClosure(entryKeys);
  const chunks = staticClosure(keysFor("src/routes/$slug.book.tsx"));
  const files = [...chunks].filter((key) => !always.has(key)).map((key) => manifest[key]?.file ?? key);
  const wanted = JSON.stringify({ "/$slug/book": files.toSorted() });
  if (JSON.stringify(listed) !== wanted) {
    console.error(
      `page-files.json is not what /$slug/book loads.\n  it says ${JSON.stringify(listed)}\n  want    ${wanted}`,
    );
    process.exit(1);
  }
}

console.table(rows);
checkPageFiles();
if (breaches.length > 0) {
  console.error(`Bundle budget exceeded:\n${breaches.map((line) => `  ${line}`).join("\n")}`);
  process.exit(1);
}
console.log("Bundle budgets met.");
