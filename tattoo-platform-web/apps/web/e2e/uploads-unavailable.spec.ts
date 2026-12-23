import type { BrowserContext, Page, Request } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { contextOptions, copy, navLinks, signIn } from "./support.ts";

// A server with no blob store (ruling T26): `/me` says `uploadsAvailable: false`, and the console looks as
// it did before the portfolio. The real dev API has a disk store, so `/me` is patched here; every other
// request reaches the API as it is. The mode with uploads is pinned by home.spec.ts and portfolio.spec.ts.
// One owner sign-in for the file.

const say = copy("pt-PT");
const POST_ID = "00000000-0000-4000-8000-000000000001";
/** Unique per run, so the bio saved here is never one from an earlier run. */
const RUN = Date.now().toString(36);

test.describe.configure({ mode: "serial" });

const made: { owner?: BrowserContext } = {};

/** Requests to the posts or the uploads, which a console without uploads never makes. */
function uploadRequests(page: Page): Request[] {
  const seen: Request[] = [];
  page.on("request", (request) => {
    const { pathname } = new URL(request.url());
    if (pathname.startsWith("/api/posts") || pathname.startsWith("/api/media")) {
      seen.push(request);
    }
  });
  return seen;
}

/** The media id of the profile's `slot`, or null when it has none. */
function mediaIdOf(profile: unknown, slot: "cover" | "logo"): string | null {
  const image: unknown = typeof profile === "object" && profile !== null ? Reflect.get(profile, slot) : undefined;
  const id: unknown = typeof image === "object" && image !== null ? Reflect.get(image, "mediaId") : undefined;
  // oxlint-disable-next-line unicorn/no-null -- the API's own "none"
  return typeof id === "string" ? id : null;
}

/** The saved cover's and logo's ids, as the console's save sends them: null when there is none. */
async function savedImageIds(page: Page): Promise<{ coverMediaId: string | null; logoMediaId: string | null }> {
  const response = await page.request.get("/api/studio/profile");
  expect(response.ok(), "GET /studio/profile").toBe(true);
  const profile: unknown = await response.json();
  return { coverMediaId: mediaIdOf(profile, "cover"), logoMediaId: mediaIdOf(profile, "logo") };
}

function ownerPage(): Promise<Page> {
  if (made.owner === undefined) {
    throw new Error("the setup did not sign the owner in");
  }
  return made.owner.newPage();
}

test.beforeAll(async ({ browser }, testInfo) => {
  made.owner = await browser.newContext(contextOptions(testInfo.project.use));
  // Exactly `/api/me`: not `/api/me/active-tenant`, and not `/api/media/...`.
  await made.owner.route(
    (url) => url.pathname === "/api/me",
    async (route) => {
      const response = await route.fetch();
      const me: unknown = await response.json();
      if (typeof me !== "object" || me === null || !("uploadsAvailable" in me)) {
        throw new Error(`GET /me answered ${JSON.stringify(me)}`);
      }
      await route.fulfill({ response, json: { ...me, uploadsAvailable: false } });
    },
  );
  const page = await made.owner.newPage();
  await signIn(page, say);
  await page.waitForURL("**/app");
  await page.close();
});

test.afterAll(async () => {
  await made.owner?.close();
});

test("the owner's navigation has no Portfólio", async () => {
  const page = await ownerPage();
  await page.goto("/app");
  expect(await navLinks(page, say)).toStrictEqual([
    say("nav_home"),
    say("nav_agenda"),
    say("nav_intakes"),
    say("nav_clients"),
    say("nav_vip"),
    say("nav_campaigns"),
    say("nav_insights"),
    say("nav_polls"),
    say("nav_styles"),
    say("nav_guests"),
    say("nav_studio"),
  ]);
  await page.close();
});

test("the home is the client list, with its own title and primary action, and asks for no posts", async () => {
  const page = await ownerPage();
  const seen = uploadRequests(page);
  await page.goto("/app");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("clients_title"));
  await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1);
  await expect(page.getByTestId("client-row").first()).toBeVisible();
  await expect(page.getByRole("link", { name: say("clients_new") })).toHaveCount(1);
  await expect(page.getByRole("region", { name: say("home_recent_title") })).toHaveCount(0);
  await expect(page.getByRole("link", { name: say("portfolio_new") })).toHaveCount(0);
  expect(await seriousViolations(page), "axe on /app without uploads").toStrictEqual([]);
  expect(seen.map((request) => request.url())).toStrictEqual([]);
  await page.close();
});

test("every portfolio page, reached by its address, says calmly that it is not available yet", async () => {
  const page = await ownerPage();
  const seen = uploadRequests(page);
  for (const path of ["/app/portfolio", "/app/portfolio/new", `/app/portfolio/${POST_ID}`]) {
    // oxlint-disable-next-line no-await-in-loop -- one page, visited in turn
    await page.goto(path);
    // oxlint-disable-next-line no-await-in-loop -- as above
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("portfolio_title"));
    // oxlint-disable-next-line no-await-in-loop -- as above
    await expect(page.getByText(say("portfolio_unavailable"))).toBeVisible();
  }
  expect(await seriousViolations(page), "axe on /app/portfolio without uploads").toStrictEqual([]);
  expect(seen.map((request) => request.url())).toStrictEqual([]);
  await page.close();
});

test("the studio page keeps the bio editable, shows the image slots as unavailable, and never uploads", async () => {
  const page = await ownerPage();
  const uploads: string[] = [];
  page.on("request", (request) => {
    if (request.method() === "POST" && new URL(request.url()).pathname === "/api/media/uploads") {
      uploads.push(request.url());
    }
  });
  await page.goto("/app/studio");
  const bio = page.getByLabel(say("profile_bio_label"));
  await expect(bio).toBeEditable();
  // Both slots, the cover and the logo, say it calmly, and neither offers a picker.
  await expect(page.getByText(say("media_unavailable"))).toHaveCount(2);
  await expect(page.getByLabel(say("profile_cover_add"))).toHaveCount(0);
  await expect(page.getByLabel(say("profile_logo_add"))).toHaveCount(0);
  await expect(page.getByLabel(say("profile_cover_replace"))).toHaveCount(0);
  await expect(page.getByLabel(say("profile_logo_replace"))).toHaveCount(0);

  // Saving the bio keeps the saved cover and logo: the ids go with it, never null.
  const saved = await savedImageIds(page);
  const before = await bio.inputValue();
  await bio.fill(`${before} ${RUN}`);
  const put = page.waitForRequest(
    (request) => request.method() === "PUT" && request.url().endsWith("/api/studio/profile"),
  );
  await page.getByRole("button", { name: say("profile_save"), exact: true }).click();
  await expect(page.getByText(say("profile_saved"))).toBeVisible();
  const request = await put;
  const body: unknown = request.postDataJSON();
  expect(body).toMatchObject(saved);
  await bio.fill(before);
  await page.getByRole("button", { name: say("profile_save"), exact: true }).click();
  await expect(page.getByText(say("profile_saved"))).toBeVisible();
  expect(await savedImageIds(page)).toStrictEqual(saved);
  expect(await seriousViolations(page), "axe on /app/studio without uploads").toStrictEqual([]);
  expect(uploads).toStrictEqual([]);
  await page.close();
});
