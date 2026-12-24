import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { reseed } from "./global-setup.ts";
import { copy, navLinks, signIn } from "./support.ts";

// The insights screen (Phase 2d, Task 11c), as the owner opens it on the phone the console is designed
// for first. It leans on the seed's signals (cmd/seed/insights.go): clients in every status, so the
// chart has bars and "A perder atenção" has rows. Only their presence is asserted, never a count: the
// statuses move with the calendar, and other specs leave clients and polls behind. Read-only, with one
// owner sign-in and a reseed on each side, as `styles.spec.ts`.

const say = copy("pt-PT");

test.beforeAll(reseed);
test.afterAll(reseed);

test("the owner opens the insights from the nav and sees the status chart and who is fading", async ({ page }) => {
  await signIn(page, say);
  await page.waitForURL("**/app");
  expect(await navLinks(page, say)).toContain(say("nav_insights"));

  await page.goto("/app/insights");
  await expect(page.getByRole("heading", { level: 1, name: say("insights_title") })).toBeVisible();

  // The chart: a labelled figure with drawn bars, its legend in words, and the same numbers as a table.
  const chart = page.getByRole("region", { name: say("insights_chart_title") });
  const figure = chart.getByRole("figure", { name: say("insights_chart_label") });
  await expect(figure).toBeVisible();
  await expect(figure.locator(".recharts-bar-rectangle path").first()).toBeVisible();
  const legend = figure.getByRole("list", { name: say("insights_col_status") });
  await expect(legend.getByRole("listitem")).toHaveText([
    say("client_engagement_new"),
    say("client_engagement_active"),
    say("client_engagement_fading"),
    say("client_engagement_lost"),
  ]);

  // The fading list: at least one client, each with a link to their page and a personal link to copy.
  const fading = page.getByRole("region", { name: say("insights_fading_title") });
  const firstRow = fading.getByRole("row").nth(1);
  await expect(firstRow.getByRole("link")).toBeVisible();
  await expect(firstRow.getByRole("button", { name: say("client_link_copy") })).toBeVisible();

  // The rankings and what people look at.
  await expect(
    page
      .getByRole("region", { name: say("insights_most_title") })
      .getByRole("row")
      .nth(1),
  ).toBeVisible();
  await expect(
    page
      .getByRole("region", { name: say("insights_least_title") })
      .getByRole("row")
      .nth(1),
  ).toBeVisible();
  await expect(
    page
      .getByRole("region", { name: say("insights_styles_title") })
      .getByRole("row")
      .nth(1),
  ).toBeVisible();
  await expect(page.getByRole("heading", { level: 2, name: say("insights_posts_title") })).toBeVisible();
  expect(await seriousViolations(page), "axe on /app/insights").toStrictEqual([]);

  // The numbers behind the chart, one row per month under the header.
  await chart.getByRole("button", { name: say("insights_chart_numbers") }).click();
  // The header row plus the 12 months the API always sends.
  await expect(chart.getByRole("table").getByRole("row")).toHaveCount(13);
  expect(await seriousViolations(page), "axe on /app/insights with the numbers open").toStrictEqual([]);

  // A fading client's personal link: minted on the press and shown, copied or to copy by hand.
  await firstRow.getByRole("button", { name: say("client_link_copy") }).click();
  const link = await fading.getByRole("textbox", { name: say("client_link_field") }).inputValue();
  expect(new URL(link).pathname).toMatch(/^\/c\/[\w-]+$/u);
  expect(await seriousViolations(page), "axe on /app/insights with a copied link").toStrictEqual([]);
});

/** What `getInsightsRequests` answers for a studio with a few requests: the seed keeps none. */
const REQUESTS = {
  months: Array.from({ length: 12 }, (_unused, index) => ({
    month: `2026-${String(index + 1).padStart(2, "0")}`,
    received: index,
    answered: Math.floor(index / 2),
    booked: Math.floor(index / 4),
  })),
  sources: [
    { source: "instagram", received: 40, answered: 20, booked: 9 },
    { source: "walk_in", received: 20, answered: 8, booked: 4 },
    { received: 6, answered: 2, booked: 0 },
  ],
  styles: [
    {
      styleId: "60000000-0000-4000-8000-000000000001",
      name: "Neotradicionalíssimo",
      received: 60,
      answered: 28,
      booked: 13,
    },
    { received: 6, answered: 2, booked: 0 },
  ],
  zones: [{ zone: "upper_back", received: 66, answered: 30, booked: 13 }],
  medianReplyMinutes: 300,
  replies: 30,
  waiting: 2,
};

/** A style a studio named itself, in one long word. */
const LONG_STYLE = {
  styleId: "60000000-0000-4000-8000-000000000001",
  name: "Neotradicionalíssimo",
  clients: 4,
  attributedViews: 9,
  anonymousViews: 31,
};

/** An overview with that style, so that the test does not lean on the names other specs leave behind. */
const OVERVIEW = {
  computedAt: "2026-12-24T04:00:00Z",
  months: REQUESTS.months.map(({ month }) => ({ month, new: 1, active: 2, fading: 0, lost: 0 })),
  topStyles: [LONG_STYLE],
  topPosts: [],
};

test("the owner sees where requests come from, and what to do when there are none", async ({ page }) => {
  await signIn(page, say);
  await page.waitForURL("**/app");
  await page.goto("/app/insights");
  const requests = page.getByRole("region", { name: say("insights_requests_title"), exact: true });
  await expect(requests.getByText(say("insights_requests_empty"))).toBeVisible();
  await expect(requests.getByRole("link", { name: say("inbox_form_link") })).toBeVisible();

  await page.route("**/api/insights/requests", async (route) => {
    await route.fulfill({ json: REQUESTS });
  });
  await page.route("**/api/insights/overview", async (route) => {
    await route.fulfill({ json: OVERVIEW });
  });
  await page.reload();
  const months = requests.getByRole("region", { name: say("insights_requests_by_month") });
  // The header row and the five newest months.
  await expect(months.getByRole("row")).toHaveCount(6);
  await expect(requests.getByRole("link", { name: say("insights_requests_waiting_open") })).toBeVisible();
  // On a small phone too, with a long word for a style, no table is wider than the screen: its last column would be
  // out of sight, and axe wants what scrolls to take the focus.
  await page.setViewportSize({ width: 360, height: 780 });
  const styles = page.getByRole("region", { name: say("insights_styles_title") });
  await expect(styles.getByText(LONG_STYLE.name)).toBeVisible();
  const overflows = await requests
    .getByRole("table")
    .or(styles.getByRole("table"))
    .evaluateAll((tables) => tables.map((table) => table.scrollWidth - (table.parentElement?.clientWidth ?? 0)));
  expect(overflows).toStrictEqual([0, 0, 0, 0, 0]);
  expect(await seriousViolations(page), "axe on /app/insights with requests").toStrictEqual([]);
});
