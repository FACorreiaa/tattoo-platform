import type { Browser, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { deleteAllPosts, publishPost, setProfile, signedInStudio, uploadImage } from "./fixtures/images.ts";
import { bookableService, contextOptions, copy, signIn } from "./support.ts";

// The design spec: the largest thing on a public page is there within 2 seconds on 4G. Each visit is a first
// one, with nothing cached, on a phone about four times slower than this machine.

const LIMIT_MS = 2000;
const VISITS = 3;
/** Chrome's own "Fast 4G": 9 Mbit/s down, 1.5 up, 165 ms there and back; a tenth goes on overhead. In bytes. */
const FOUR_G = { offline: false, latency: 165, downloadThroughput: 1_012_500, uploadThroughput: 168_750 };
const SLOWER_CPU = 4;
const PHOTOS = 6;
/** How much a dot differs from the next: enough for a cover of about 300 KiB, a detailed photo's weight. */
const GRAIN = 16;
/** Long enough after the page is quiet for a late, larger picture to count. */
const QUIET_MS = 500;
const GIVE_UP_MS = 30_000;

/** A JPEG with the grain of a photo, so that it weighs what one does (a drawing weighs almost nothing). */
async function photo(page: Page, width: number, height: number): Promise<Buffer> {
  const url = await page.evaluate(
    ([wide, high, grain]) => {
      const canvas = document.createElement("canvas");
      canvas.width = wide;
      canvas.height = high;
      const context = canvas.getContext("2d");
      const image = context?.createImageData(wide, high);
      if (!context || !image) {
        throw new Error("no canvas");
      }
      for (let at = 0; at < image.data.length; at += 4) {
        const light = 110 + 60 * Math.sin(at / 9000) + Math.random() * grain;
        image.data.set([light, light * 0.85, light * 0.75, 255], at);
      }
      context.putImageData(image, 0, 0);
      return canvas.toDataURL("image/jpeg", 0.9);
    },
    [width, height, GRAIN] as const,
  );
  return Buffer.from(url.slice(url.indexOf(",") + 1), "base64");
}

/** Opens `path` as a first visit and says when its largest thing was painted, and how much came over the line. */
async function visit(browser: Browser, path: string): Promise<{ ms: number; kib: number; what: string }> {
  const context = await browser.newContext(contextOptions(test.info().project.use));
  try {
    const page = await context.newPage();
    const session = await context.newCDPSession(page);
    await session.send("Network.enable");
    await session.send("Network.emulateNetworkConditions", FOUR_G);
    await session.send("Emulation.setCPUThrottlingRate", { rate: SLOWER_CPU });
    let bytes = 0;
    const files: string[] = [];
    page.on("request", (request) => {
      if (["image", "script"].includes(request.resourceType())) {
        files.push(request.url());
      }
    });
    session.on("Network.loadingFinished", ({ encodedDataLength }) => {
      bytes += encodedDataLength;
    });
    await page.goto(path, { waitUntil: "networkidle", timeout: GIVE_UP_MS });
    await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
    await page.waitForTimeout(QUIET_MS);
    const largest = await page.evaluate(
      () =>
        // oxlint-disable-next-line promise/avoid-new -- an observer has no promise of its own
        new Promise<{ ms: number; what: string }>((resolve) => {
          new PerformanceObserver((list) => {
            const last = list.getEntries().at(-1) as (PerformanceEntry & { element?: Element }) | undefined;
            resolve({ ms: last?.startTime ?? Infinity, what: last?.element?.tagName.toLowerCase() ?? "nothing" });
          }).observe({ type: "largest-contentful-paint", buffered: true });
        }),
    );
    // The server's preload of the cover, the app's own and the <img> must all ask for the same file; so must the
    // server's preload of a script and what imports it.
    expect(files, "no picture or script is asked for twice").toStrictEqual([...new Set(files)]);
    return { ...largest, kib: bytes / 1024 };
  } finally {
    await context.close();
  }
}

/** The demo studio with a cover, a logo and a gallery. Returns the address of one of its posts. */
async function furnish(page: Page): Promise<string> {
  const studio = await signedInStudio(page.request);
  await deleteAllPosts(studio);
  await setProfile(studio, {
    bio: "Linha fina e blackwork.",
    links: [{ kind: "instagram", value: "tp.demo.estudio" }],
    coverMediaId: await uploadImage(studio, "cover", await photo(page, 1600, 1000)),
    logoMediaId: await uploadImage(studio, "logo", await photo(page, 512, 512)),
  });
  let post = "";
  for (let number = 1; number <= PHOTOS; number += 1) {
    // oxlint-disable-next-line no-await-in-loop -- the media queue works one image at a time anyway
    const images = [{ jpeg: await photo(page, 1200, 1500), alt: `Peça ${number}` }];
    // oxlint-disable-next-line no-await-in-loop -- as above
    post = await publishPost(studio, { caption: `Peça ${number}`, images });
  }
  return `/demo/p/${post}`;
}

/** The middle of a few first visits to `path`, printed with the others. */
async function middleVisit(browser: Browser, path: string): Promise<number> {
  const seen = [];
  for (let nth = 0; nth < VISITS; nth += 1) {
    // oxlint-disable-next-line no-await-in-loop -- one at a time: they would share the line and the processor
    seen.push(await visit(browser, path));
  }
  const [, middle] = seen.toSorted((one, other) => one.ms - other.ms);
  const times = seen.map(({ ms }) => Math.round(ms)).join(", ");
  console.log(`${path}: ${times} ms; the largest is <${middle?.what}>; ${Math.round(middle?.kib ?? 0)} KiB in all`);
  return middle?.ms ?? Infinity;
}

test("each public page shows within two seconds on 4G", async ({ page, browser }) => {
  await signIn(page, copy("pt-PT"));
  await page.waitForURL("**/app");
  const post = await furnish(page);
  // Without a service the page has only a sentence to show.
  const book = `/demo/book?service=${await bookableService(page.request)}`;
  for (const path of ["/demo", post, "/demo/intake", book]) {
    // oxlint-disable-next-line no-await-in-loop -- as in middleVisit
    expect.soft(await middleVisit(browser, path), `${path}, the middle of ${VISITS} visits`).toBeLessThan(LIMIT_MS);
  }
});
