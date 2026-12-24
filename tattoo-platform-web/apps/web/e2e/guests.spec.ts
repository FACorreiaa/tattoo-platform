import { randomUUID } from "node:crypto";

import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { reseed } from "./global-setup.ts";
import { contextOptions, copy, navLinks, signIn, studioDay, switcher, switchStudio, typeDate } from "./support.ts";

const say = copy("pt-PT");
const GUEST = "guest@estudio.test";
const DEMO_STUDIO = "Estúdio Tinta Demo";
const GUEST_STUDIO = "Estúdio Convidado";
// The seed assigns the guest the demo studio's first three clients; Diogo Martins is not one of them.
const ASSIGNED = ["Ana Ferreira", "Beatriz Santos", "Carlos Oliveira"];
const NOT_ASSIGNED = "Diogo Martins";

// This spec asks for two sign-in links; the specs after it need the hour's allowance back.
test.afterAll(reseed);

test("the owner sees the demo studio's guest spots grouped by where they stand", async ({ page }) => {
  await signIn(page, say);
  await page.waitForURL("**/app");
  expect(await navLinks(page, say)).toStrictEqual([
    say("nav_home"),
    say("nav_agenda"),
    say("nav_intakes"),
    say("nav_clients"),
    say("nav_vip"),
    say("nav_campaigns"),
    say("nav_insights"),
    say("nav_polls"),
    say("nav_portfolio"),
    say("nav_styles"),
    say("nav_guests"),
    say("nav_studio"),
  ]);

  await page.goto("/app/guests");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("guests_title"));
  // The seed keeps the guest a confirmed spot around today and an invitation 40 days ahead. On an older
  // database an earlier spot can still be in its window too, so each group may hold more than one.
  const now = page.getByRole("region", { name: say("guests_group_active") });
  const next = page.getByRole("region", { name: say("guests_group_upcoming") });
  await expect(now.getByText(GUEST).first()).toBeVisible();
  await expect(next.getByText(GUEST).first()).toBeVisible();
  await expect(next.getByText(say("guest_status_invited")).first()).toBeVisible();
  await expect(page.getByRole("heading", { level: 2, name: say("invite_title") })).toBeVisible();
  await expect(page.getByLabel(say("window_time_zone_label"))).toHaveValue("Europe/Lisbon");
  expect(await seriousViolations(page), "axe on /app/guests").toStrictEqual([]);
});

test("the guest sees only their own clients, and switches to their studio and back", async ({ page }) => {
  await signIn(page, say, GUEST);
  await page.waitForURL("**/app");
  // The session opens on the guest's earliest membership; both were seeded together, so either may come first.
  await expect(switcher(page, say, DEMO_STUDIO).or(switcher(page, say, GUEST_STUDIO))).toBeVisible();
  if (await switcher(page, say, GUEST_STUDIO).isVisible()) {
    await switchStudio(page, say, { from: GUEST_STUDIO, to: DEMO_STUDIO });
  }

  expect(await navLinks(page, say)).toStrictEqual([say("nav_home"), say("nav_portfolio"), say("nav_my_clients")]);
  await Promise.all(
    ASSIGNED.map((name) => expect(page.getByTestId("client-row").filter({ hasText: name })).toBeVisible()),
  );
  await expect(page.getByText(NOT_ASSIGNED)).toHaveCount(0);
  expect(await seriousViolations(page), "axe on the guest's clients").toStrictEqual([]);

  await switcher(page, say, DEMO_STUDIO).click();
  const own = page.getByRole("menuitemradio", { name: GUEST_STUDIO });
  await expect(own).toContainText(say("member_role_owner"));
  await expect(page.getByRole("menuitemradio", { name: DEMO_STUDIO })).toHaveAttribute("aria-checked", "true");
  expect(await seriousViolations(page), "axe with the studio menu open").toStrictEqual([]);
  await own.click();
  await expect(switcher(page, say, GUEST_STUDIO)).toBeVisible();
  // A switch made here is not a switch from another tab.
  await expect(page.getByText(say("studio_changed"))).toHaveCount(0);
  // The guest owns this one, so its clients are on their own page.
  await page.goto("/app/clients");
  await expect(page.getByTestId("client-row").filter({ hasText: "Helena Duarte" })).toBeVisible();
  await expect(page.getByText(ASSIGNED[0] ?? "")).toHaveCount(0);
  expect(await navLinks(page, say)).toStrictEqual([
    say("nav_home"),
    say("nav_agenda"),
    say("nav_intakes"),
    say("nav_clients"),
    say("nav_vip"),
    say("nav_campaigns"),
    say("nav_insights"),
    say("nav_polls"),
    say("nav_portfolio"),
    say("nav_styles"),
    say("nav_guests"),
    say("nav_studio"),
  ]);
  expect(await seriousViolations(page), "axe in the guest's own studio").toStrictEqual([]);

  await switchStudio(page, say, { from: GUEST_STUDIO, to: DEMO_STUDIO });
  await expect(page.getByTestId("client-row").filter({ hasText: ASSIGNED[0] ?? "" })).toBeVisible();
  await expect(page.getByText(say("studio_changed"))).toHaveCount(0);
});

const CLIENT_PAGE = /\/app\/clients\/(?<id>[\da-f-]{36})$/u;
const GUEST_CLIENT = "Rui Guest";

interface Journey {
  /** A fresh address per run: the sign-in limit is per user, so a new guest always has the hour's allowance. */
  email: string;
  /** Unique too, because the owner's "Cancelar" is named after it. */
  guestName: string;
  /** A seeded client of the owner's, never assigned to this guest. */
  ownerClientId: string;
  /** The guest's own client, once created. */
  guestClientId: string;
}

/** Step 1: the owner finds a seeded client's id, then invites the guest for today to today + 2. */
async function ownerInvites(owner: Page, journey: Journey): Promise<void> {
  await signIn(owner, say);
  await owner.waitForURL("**/app");
  await owner.goto(`/app/clients?q=${encodeURIComponent(NOT_ASSIGNED)}`);
  const seeded = owner.getByTestId("client-row").filter({ hasText: NOT_ASSIGNED }).getByRole("link");
  const href = (await seeded.getAttribute("href")) ?? "";
  journey.ownerClientId = CLIENT_PAGE.exec(href)?.groups?.["id"] ?? "";
  expect(journey.ownerClientId, "a seeded client's id").not.toBe("");
  expect(await seriousViolations(owner), "axe on the owner's client search").toStrictEqual([]);

  await owner.goto("/app/guests");
  await owner.getByLabel(say("invite_email_label")).fill(journey.email);
  await owner.getByLabel(say("invite_name_label")).fill(journey.guestName);
  await typeDate(owner, say("invite_starts_label"), studioDay(0));
  await typeDate(owner, say("invite_ends_label"), studioDay(2));
  await owner.getByRole("button", { name: say("invite_submit") }).click();
  await expect(owner.getByText(say("invite_sent", { email: journey.email }))).toBeVisible();
  expect(await seriousViolations(owner), "axe on /app/guests after inviting").toStrictEqual([]);
}

/**
 * Step 2: the guest signs in. Their one studio is the demo studio, so there is no switcher: the console
 * opens on it, gated by the spot's status until they accept.
 */
async function guestAccepts(guest: Page, journey: Journey): Promise<void> {
  await signIn(guest, say, journey.email);
  await guest.waitForURL("**/app");
  await expect(guest.getByRole("heading", { level: 1 })).toHaveText(DEMO_STUDIO);
  await expect(guest.getByText(say("spot_invited"))).toBeVisible();
  await expect(switcher(guest, say, DEMO_STUDIO)).toHaveCount(0);
  expect(await seriousViolations(guest), "axe on the invitation").toStrictEqual([]);

  await guest.getByRole("button", { name: say("spot_accept") }).click();
  // The home: the studio's name, the guest's newest posts (none yet), then their clients.
  await expect(guest.getByRole("heading", { level: 2, name: say("clients_title") })).toBeVisible();
  await expect(guest.getByText(say("clients_empty"))).toBeVisible();
  expect(await navLinks(guest, say)).toStrictEqual([say("nav_home"), say("nav_portfolio"), say("nav_my_clients")]);
  expect(await seriousViolations(guest), "axe on the guest's empty client list").toStrictEqual([]);
}

/** Step 3: the guest creates "Rui Guest" and sees exactly that one client; the nav has no Guests item. */
async function guestCreatesClient(guest: Page, journey: Journey): Promise<void> {
  await guest.getByRole("link", { name: say("clients_new") }).click();
  await guest.waitForURL("**/app/clients/new");
  expect(await seriousViolations(guest), "axe on the guest's new-client form").toStrictEqual([]);
  await guest.getByLabel(say("client_name_label")).fill(GUEST_CLIENT);
  await guest.getByLabel(say("client_phone_label")).fill("+44 7700 900112");
  await guest.getByRole("button", { name: say("client_create") }).click();
  await guest.waitForURL(CLIENT_PAGE);
  journey.guestClientId = CLIENT_PAGE.exec(new URL(guest.url()).pathname)?.groups?.["id"] ?? "";
  await expect(guest.getByRole("heading", { level: 1 })).toHaveText(GUEST_CLIENT);
  expect(await seriousViolations(guest), "axe on the guest's client page").toStrictEqual([]);

  await guest.getByRole("link", { name: say("clients_back") }).click();
  await guest.waitForURL("**/app/clients");
  await expect(guest.getByTestId("client-row")).toHaveText([GUEST_CLIENT]);
  await expect(guest.locator(`a[href="/app/clients/${journey.guestClientId}"]`)).toBeVisible();
  expect(await navLinks(guest, say)).toStrictEqual([say("nav_home"), say("nav_portfolio"), say("nav_my_clients")]);
  expect(await seriousViolations(guest), "axe on the guest's one client").toStrictEqual([]);
}

/** Step 4: a client of the owner's, opened by its address, does not exist for the guest. */
async function guestCannotOpenOwnerClient(guest: Page, journey: Journey): Promise<void> {
  await guest.goto(`/app/clients/${journey.ownerClientId}`);
  await expect(guest.getByText(say("client_not_found"))).toBeVisible();
  await expect(guest.getByText(NOT_ASSIGNED)).toHaveCount(0);
  expect(await seriousViolations(guest), "axe on the guest's not-found client").toStrictEqual([]);
  await guest.goto("/app");
  await expect(guest.getByTestId("client-row")).toHaveText([GUEST_CLIENT]);
}

/** Step 5: the owner cancels the spot, once asked to confirm; it leaves the current group for the past one. */
async function ownerCancels(owner: Page, journey: Journey): Promise<void> {
  await owner.reload();
  const cancel = owner.getByRole("button", { name: say("guest_cancel_named", { name: journey.guestName }) });
  const now = owner.getByRole("region", { name: say("guests_group_active") });
  await expect(now.getByText(journey.email)).toBeVisible();
  await cancel.click();
  const dialog = owner.getByRole("dialog", { name: say("guest_cancel_title", { name: journey.guestName }) });
  await expect(dialog).toBeVisible();
  expect(await seriousViolations(owner), "axe on the cancel dialog").toStrictEqual([]);
  await dialog.getByRole("button", { name: say("guest_cancel_keep") }).click();
  await expect(dialog).toHaveCount(0);
  await expect(cancel).toBeFocused();
  await expect(now.getByText(journey.email)).toBeVisible();

  await cancel.click();
  await dialog.getByRole("button", { name: say("guest_cancel_confirm") }).click();
  // The page behind an open dialog is hidden from role queries: only once it has gone do these say anything.
  await expect(dialog).toHaveCount(0);
  await expect(cancel).toHaveCount(0);
  await expect(now.getByText(journey.email)).toHaveCount(0);
  const past = owner.getByRole("region", { name: say("guests_group_past") });
  await expect(past.getByText(journey.email)).toBeVisible();
  await expect(past.getByRole("heading", { name: say("guests_group_past") })).toBeFocused();
  expect(await seriousViolations(owner), "axe on /app/guests after cancelling").toStrictEqual([]);
}

/** Step 6: the guest reloads and is told the spot was cancelled; no client data reaches the page. */
async function guestSeesCancelled(guest: Page): Promise<void> {
  const clientAnswers: number[] = [];
  guest.on("response", (response) => {
    if (new URL(response.url()).pathname.startsWith("/api/clients")) {
      clientAnswers.push(response.status());
    }
  });
  await guest.reload();
  await expect(guest.getByRole("heading", { level: 1 })).toHaveText(DEMO_STUDIO);
  await expect(guest.getByText(say("spot_cancelled"))).toBeVisible();
  await expect(guest.getByTestId("client-row")).toHaveCount(0);
  await expect(guest.getByText(GUEST_CLIENT)).toHaveCount(0);
  expect(await seriousViolations(guest), "axe on the cancelled spot").toStrictEqual([]);
  expect(clientAnswers, "the gated console asks for no clients").toStrictEqual([]);

  const direct = await guest.request.get("/api/clients");
  expect(direct.status()).toBe(403);
  expect(await direct.json()).toMatchObject({ code: "guest_spot_inactive" });
}

/** Step 7: the guest's client stays the studio's: the owner still has "Rui Guest". */
async function ownerKeepsClient(owner: Page, journey: Journey): Promise<void> {
  await owner.goto(`/app/clients/${journey.guestClientId}`);
  await expect(owner.getByRole("heading", { level: 1 })).toHaveText(GUEST_CLIENT);
  expect(await seriousViolations(owner), "axe on the owner's view of the guest's client").toStrictEqual([]);
}

const VIEWPORTS = [
  // The config's default: the phone the product is designed for first.
  { device: "phone", use: {} },
  {
    device: "desktop",
    use: { viewport: { width: 1280, height: 800 }, isMobile: false, hasTouch: false, deviceScaleFactor: 1 },
  },
] as const;

for (const { device, use } of VIEWPORTS) {
  test.describe(`a guest spot from invitation to cancellation, on a ${device}`, () => {
    test.use(use);

    // The owner signs in once and keeps this page for steps 1, 5 and 7; the guest has a context of their own.
    test("the guest accepts, works only on their own client, and loses access when the owner cancels", async ({
      page: owner,
      browser,
      baseURL,
      viewport,
      isMobile,
      hasTouch,
      deviceScaleFactor,
      locale,
    }) => {
      test.slow();
      const tag = randomUUID().slice(0, 8);
      const journey: Journey = {
        email: `e2e-guest-${tag}@estudio.test`,
        guestName: `E2E Guest ${tag}`,
        ownerClientId: "",
        guestClientId: "",
      };
      const context = await browser.newContext(
        contextOptions({ baseURL, viewport, isMobile, hasTouch, deviceScaleFactor, locale }),
      );
      try {
        const guest = await context.newPage();
        await test.step("1. the owner invites a new guest", () => ownerInvites(owner, journey));
        await test.step("2. the guest signs in and accepts", () => guestAccepts(guest, journey));
        await test.step("3. the guest creates their client", () => guestCreatesClient(guest, journey));
        await test.step("4. the guest cannot open an owner's client", () => guestCannotOpenOwnerClient(guest, journey));
        await test.step("5. the owner cancels the spot", () => ownerCancels(owner, journey));
        await test.step("6. the guest reloads onto the cancelled spot", () => guestSeesCancelled(guest));
        await test.step("7. the owner still has the client", () => ownerKeepsClient(owner, journey));
      } finally {
        await context.close();
      }
    });
  });
}
