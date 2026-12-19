import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { reseed } from "./global-setup.ts";
import type { Locale } from "./support.ts";
import { copy, DEMO_OWNER, followLink, LOCALES, latestEmail, nextEmail, signIn } from "./support.ts";

// The specs share the demo owner and its sign-in links, so they run one after another.
test.describe.configure({ mode: "serial" });
// This spec asks for four of the demo owner's five links an hour; under `--repeat-each` the
// specs after it (the next round's clients and guests) need the allowance back.
test.afterAll(reseed);

const DEMO_STUDIO = "Estúdio Tinta Demo";
const DEMO_CLIENTS = 24;
const SUBJECTS: Readonly<Record<Locale, string>> = {
  "pt-PT": "O teu link de acesso",
  en: "Your sign-in link",
  es: "Tu enlace de acceso",
};

/** The links the run signed in with; the reuse test spends one a second time. */
const usedLinks: string[] = [];

async function signInIn(page: Page, locale: Locale): Promise<void> {
  const say = copy(locale);
  await page.goto("/login");
  await page.locator("#locale-switcher").selectOption(locale);
  await expect(page.locator("html")).toHaveAttribute("lang", locale);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("login_title"));

  expect(await seriousViolations(page), "axe on /login").toStrictEqual([]);

  const before = await latestEmail(page.request, DEMO_OWNER);
  await page.getByLabel(say("login_email_label")).fill(DEMO_OWNER);
  await page.getByRole("button", { name: say("login_submit") }).click();
  await expect(page.getByRole("heading", { name: say("login_sent_title") })).toBeVisible();
  await expect(page.getByText(say("login_sent_body", { email: DEMO_OWNER }))).toBeVisible();

  const email = await nextEmail(page.request, DEMO_OWNER, before);
  expect(email.subject, "the email is in the chosen language").toBe(SUBJECTS[locale]);
  usedLinks.push(email.link);

  // A mail scanner opens the link first, with scripts running. That must not spend it.
  const scanner = await page.context().newPage();
  await scanner.goto(email.link);
  await expect(scanner.getByRole("heading", { level: 1 })).toHaveText(say("verify_ready_title"));
  await scanner.close();

  await page.goto(email.link);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("verify_ready_title"));
  expect(await seriousViolations(page), "axe on /auth/verify").toStrictEqual([]);
  await page.getByRole("button", { name: say("verify_sign_in") }).click();
}

async function expectDemoConsole(page: Page, locale: Locale): Promise<void> {
  const say = copy(locale);
  await page.waitForURL("**/app");
  expect(page.url(), "the token is gone from the address bar").not.toContain("token");
  await expect(page.locator("html")).toHaveAttribute("lang", locale);
  await expect(page.locator("header").getByText(DEMO_STUDIO)).toBeVisible();
  // The home: the studio's name, its newest posts, then the client list.
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(DEMO_STUDIO);
  await expect(page.getByRole("heading", { level: 2, name: say("clients_title") })).toBeVisible();
  // The seeded clients, plus any that clients.spec.ts added (the seed never deletes them).
  const rows = page.getByTestId("client-row");
  await expect(rows.first()).toBeVisible();
  const count = await rows.count();
  expect(count, "every seeded client is listed").toBeGreaterThanOrEqual(DEMO_CLIENTS);
  const total = say("clients_total", { count: String(count) });
  await expect(page.getByText(total)).toBeVisible();
  await expect(page.getByText("Outro Estúdio")).toHaveCount(0);

  expect(await seriousViolations(page), "axe on /app").toStrictEqual([]);
}

for (const locale of LOCALES) {
  test(`${locale}: signs in to the demo studio by magic link`, async ({ page }) => {
    await signInIn(page, locale);
    await expectDemoConsole(page, locale);
  });
}

test("a link that was already used says so and offers a new one", async ({ page }) => {
  const say = copy("pt-PT");
  const link = usedLinks.at(-1);
  expect(link, "an earlier test signed in").toBeDefined();
  await followLink(page, say, link ?? "/auth/verify");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText(say("verify_invalid_title"));
  await expect(page.getByText(say("verify_invalid_body"))).toBeVisible();
  await page.getByRole("link", { name: say("verify_new_link") }).click();
  await page.waitForURL("**/login");
});

test("the console sends a signed-out visitor to /login", async ({ page }) => {
  await page.goto("/app");
  await page.waitForURL("**/login");
});

test("signs out from the menu sheet on a phone", async ({ page }) => {
  const say = copy("pt-PT");
  await signIn(page, say);
  await page.waitForURL("**/app");

  // Instant sheet, so axe never measures a half-transparent title mid-entrance (DESIGN.md section 10:
  // every duration is 0 ms under reduced motion).
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.getByRole("button", { name: say("shell_menu_open") }).click();
  const sheet = page.getByRole("dialog");
  await expect(sheet.getByRole("link", { name: say("nav_home") })).toHaveAttribute("aria-current", "page");
  expect(await seriousViolations(page), "axe with the menu sheet open").toStrictEqual([]);
  await sheet.getByRole("button", { name: say("session_sign_out") }).click();
  await page.waitForURL("**/login");

  await page.goto("/app");
  await page.waitForURL("**/login");
});
