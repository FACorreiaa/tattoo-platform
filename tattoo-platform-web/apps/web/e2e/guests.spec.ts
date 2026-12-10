import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { reseed } from "./global-setup.ts";
import { copy, seriousViolations, signIn } from "./support.ts";

const say = copy("pt-PT");
const GUEST = "guest@estudio.test";
const DEMO_STUDIO = "Estúdio Tinta Demo";
const GUEST_STUDIO = "Estúdio Convidado";
// The seed assigns the guest the demo studio's first three clients; Diogo Martins is not one of them.
const ASSIGNED = ["Ana Ferreira", "Beatriz Santos", "Carlos Oliveira"];
const NOT_ASSIGNED = "Diogo Martins";

// This spec asks for two sign-in links; the specs after it need the hour's allowance back.
test.afterAll(reseed);

function switcher(page: Page, studio: string): ReturnType<Page["getByRole"]> {
  return page.getByRole("button", { name: say("switcher_trigger", { studio }) });
}

/** Opens the studio menu and chooses `to`; ends once the console shows it. */
async function switchStudio(page: Page, from: string, to: string): Promise<void> {
  await switcher(page, from).click();
  await page.getByRole("menuitemradio", { name: to }).click();
  await expect(switcher(page, to)).toBeVisible();
}

/** The navigation lives in the phone's menu sheet: opens it, reads the links, and closes it. */
async function navLinks(page: Page): Promise<string[]> {
  await page.getByRole("button", { name: say("shell_menu_open") }).click();
  const nav = page.getByRole("navigation", { name: say("shell_nav_label") });
  await expect(nav).toBeVisible();
  const links = await nav.getByRole("link").allTextContents();
  await page.getByRole("button", { name: say("shell_menu_close") }).click();
  await expect(nav).toHaveCount(0);
  return links;
}

test("the owner sees the demo studio's guest spots grouped by where they stand", async ({ page }) => {
  await signIn(page, say);
  await page.waitForURL("**/app");
  expect(await navLinks(page)).toStrictEqual([say("nav_clients"), say("nav_guests")]);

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
  await expect(switcher(page, DEMO_STUDIO).or(switcher(page, GUEST_STUDIO))).toBeVisible();
  if (await switcher(page, GUEST_STUDIO).isVisible()) {
    await switchStudio(page, GUEST_STUDIO, DEMO_STUDIO);
  }

  expect(await navLinks(page)).toStrictEqual([say("nav_my_clients")]);
  await Promise.all(
    ASSIGNED.map((name) => expect(page.getByTestId("client-row").filter({ hasText: name })).toBeVisible()),
  );
  await expect(page.getByText(NOT_ASSIGNED)).toHaveCount(0);
  expect(await seriousViolations(page), "axe on the guest's clients").toStrictEqual([]);

  await switcher(page, DEMO_STUDIO).click();
  const own = page.getByRole("menuitemradio", { name: GUEST_STUDIO });
  await expect(own).toContainText(say("member_role_owner"));
  await expect(page.getByRole("menuitemradio", { name: DEMO_STUDIO })).toHaveAttribute("aria-checked", "true");
  expect(await seriousViolations(page), "axe with the studio menu open").toStrictEqual([]);
  await own.click();
  await expect(switcher(page, GUEST_STUDIO)).toBeVisible();
  await expect(page.getByTestId("client-row").filter({ hasText: "Helena Duarte" })).toBeVisible();
  await expect(page.getByText(ASSIGNED[0] ?? "")).toHaveCount(0);
  // A switch made here is not a switch from another tab.
  await expect(page.getByText(say("studio_changed"))).toHaveCount(0);
  expect(await navLinks(page)).toStrictEqual([say("nav_clients"), say("nav_guests")]);
  expect(await seriousViolations(page), "axe in the guest's own studio").toStrictEqual([]);

  await switchStudio(page, GUEST_STUDIO, DEMO_STUDIO);
  await expect(page.getByTestId("client-row").filter({ hasText: ASSIGNED[0] ?? "" })).toBeVisible();
  await expect(page.getByText(say("studio_changed"))).toHaveCount(0);
});
