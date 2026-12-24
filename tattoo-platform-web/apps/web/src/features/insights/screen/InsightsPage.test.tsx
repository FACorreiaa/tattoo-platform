import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { formatAgo } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Handler, Routes } from "@/testing/stubApi.ts";
import { json, pause, stubApi } from "@/testing/stubApi.ts";

import { insightsPageAs } from "./insightsHarness.tsx";
import { InsightsPage } from "./InsightsPage.tsx";
import {
  ANA,
  ANA_LAST_AT,
  BRUNO,
  BUSY,
  CARLA,
  COMPUTED_AT,
  ENGAGEMENT_BY_ORDER,
  LINKED_POST,
  NO_REQUESTS,
  QUIET,
} from "./overviewFixtures.ts";
import { staleText } from "./staleText.ts";

const OVERVIEW = "GET /insights/overview";
const REQUESTS = "GET /insights/requests";
const ENGAGEMENT = "GET /insights/engagement";
const POSTS = "GET /posts";
const MINT = `POST /clients/${ANA.clientId}/link`;
const LINK = "https://tp.test/c/a-fresh-token";

/** `listEngagement`, answering each `order` with its own clients. */
const engagement: Handler = (request) => {
  const order = new URL(request.url).searchParams.get("order") ?? "";
  return Response.json({ items: ENGAGEMENT_BY_ORDER[order] ?? [] });
};

/** The console's posts: the one the overview links to, and not the one deleted since. */
const posts = json(200, {
  items: [{ id: LINKED_POST, caption: "", state: "published", artistUserId: "u1", media: [], styleIds: [] }],
  total: 1,
});

function show(role: Parameters<typeof insightsPageAs>[0], routes: Routes = {}): ReturnType<typeof stubApi> {
  const seen = stubApi({
    [OVERVIEW]: json(200, BUSY),
    [REQUESTS]: json(200, NO_REQUESTS),
    [ENGAGEMENT]: engagement,
    [POSTS]: posts,
    ...routes,
  });
  renderRoutes({ "/app/insights": insightsPageAs(role) }, "/app/insights");
  return seen;
}

/** A clipboard call that fails, as in a browser that refuses the page its clipboard. */
async function refuse(): Promise<void> {
  await Promise.resolve();
  throw new Error("no clipboard");
}

/** A browser whose clipboard refuses everything: the link has to be shown to copy by hand. */
function refuseClipboard(): void {
  vi.stubGlobal("navigator", { clipboard: { write: refuse, writeText: refuse } });
}

function region(name: string): Promise<HTMLElement> {
  return screen.findByRole("region", { name });
}

/** The cells of a table's body rows, as text. */
function cells(table: HTMLElement): string[][] {
  const [, ...rows] = within(table).getAllByRole("row");
  return rows.map((row) =>
    within(row)
      .getAllByRole("cell")
      .map((cell) => cell.textContent),
  );
}

describe(InsightsPage, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  describe("for staff, in a studio with signals", () => {
    it("shows the status chart with its numbers, and says when the statuses are not from today", async () => {
      expect.assertions(4);

      show("artist");
      const chart = await region(m.insights_chart_title());
      const stale = String(staleText(COMPUTED_AT));

      expect(within(chart).getByRole("figure", { name: m.insights_chart_label() })).toBeDefined();
      expect(screen.getByText(stale)).toBeDefined();

      fireEvent.click(within(chart).getByRole("button", { name: m.insights_chart_numbers() }));
      const numbers = await within(chart).findByRole("table");

      expect(cells(numbers)).toHaveLength(12);
      expect(cells(numbers).at(-1)).toStrictEqual(["dezembro de 2026", "0", "12", "3", "1"]);
    });

    it("lists who is fading, with the last visit, a link to the client and a personal link to copy", async () => {
      expect.assertions(4);

      const seen = show("owner");
      const fading = await region(m.insights_fading_title());
      const row = await within(fading).findByRole("row", { name: new RegExp(ANA.name, "u") });
      const lastVisit = m.client_insights_last({ when: formatAgo(ANA_LAST_AT) });

      expect(within(row).getByRole("link", { name: ANA.name }).getAttribute("href")).toBe(
        `/app/clients/${ANA.clientId}`,
      );
      expect(within(row).getByText(lastVisit)).toBeDefined();
      expect(within(row).getByRole("button", { name: m.client_link_copy() })).toBeDefined();
      expect(seen.filter(({ key }) => key === ENGAGEMENT).map(({ query }) => query)).toContain(
        "?order=fading&limit=20",
      );
    });

    it("mints a personal link on the press and shows it to copy by hand when the clipboard refuses", async () => {
      expect.assertions(3);

      refuseClipboard();
      const seen = show("owner", { [MINT]: json(201, { url: LINK }) });
      const fading = await region(m.insights_fading_title());
      fireEvent.click(await within(fading).findByRole("button", { name: m.client_link_copy() }));
      const field = await within(fading).findByLabelText<HTMLInputElement>(m.client_link_field());

      expect(field.value).toBe(LINK);
      expect(within(fading).getByText(m.client_link_manual())).toBeDefined();
      expect(seen.filter(({ key }) => key === MINT)).toHaveLength(1);
    });

    it("says so when a personal link could not be made", async () => {
      expect.assertions(1);

      show("owner", { [MINT]: json(404, { code: "client_not_found", message: "gone" }) });
      const fading = await region(m.insights_fading_title());
      fireEvent.click(await within(fading).findByRole("button", { name: m.client_link_copy() }));

      await expect(within(fading).findByText(m.client_link_failed())).resolves.toBeDefined();
    });

    it("ranks the most and the least engaged, each with their status in words and their points", async () => {
      expect.assertions(3);

      show("assistant");
      const most = await region(m.insights_most_title());
      const mostTable = await within(most).findByRole("table");
      const least = await region(m.insights_least_title());
      const leastTable = await within(least).findByRole("table");

      expect(cells(mostTable)).toStrictEqual([
        [BRUNO.name, m.client_engagement_active(), "80"],
        [`${ANA.name}Gold`, m.client_engagement_fading(), "12"],
      ]);
      expect(cells(leastTable)).toStrictEqual([[CARLA.name, m.client_engagement_lost(), "1"]]);
      expect(within(leastTable).getByRole("link", { name: CARLA.name })).toBeDefined();
    });

    it("lists the top styles with their attributed and anonymous views apart", async () => {
      expect.assertions(2);

      show("owner");
      const styles = await region(m.insights_styles_title());
      const table = within(styles).getByRole("table");

      expect(
        within(table)
          .getAllByRole("columnheader")
          .map((header) => header.textContent),
      ).toStrictEqual([
        m.insights_col_style(),
        m.insights_col_clients(),
        m.insights_col_attributed(),
        m.insights_col_anonymous(),
      ]);
      expect(cells(table)).toStrictEqual([
        ["Fine line", "4", "9", "31"],
        ["Blackwork", "1", "2", "0"],
      ]);
    });

    it("links a top post the console still has, and shows one it cannot find without a link", async () => {
      expect.assertions(3);

      show("owner");
      const top = await region(m.insights_posts_title());
      const linked = await within(top).findByRole("link", { name: "Rosa no antebraço" });

      expect(linked.getAttribute("href")).toBe(`/app/portfolio/${LINKED_POST}`);
      expect(within(top).getByText("Cobra antiga")).toBeDefined();
      expect(within(top).queryByRole("link", { name: "Cobra antiga" })).toBeNull();
    });

    it("shows the top posts without links when the posts cannot be listed, and never an error for it", async () => {
      expect.assertions(4);

      const seen = show("owner", { [POSTS]: json(500, { code: "internal", message: "down" }) });
      const top = await region(m.insights_posts_title());

      expect(within(top).getByText("Rosa no antebraço")).toBeDefined();

      await waitFor(() => {
        expect(seen.filter(({ key }) => key === POSTS)).not.toHaveLength(0);
      });
      await pause(50);

      expect(within(top).queryAllByRole("link")).toStrictEqual([]);
      expect(within(top).queryByRole("alert")).toBeNull();
    });

    it("says no client is fading when the list is empty", async () => {
      expect.assertions(1);

      show("owner", { [ENGAGEMENT]: json(200, { items: [] }) });
      const fading = await region(m.insights_fading_title());

      await expect(within(fading).findByText(m.insights_fading_empty())).resolves.toBeDefined();
    });

    it("says a list could not be loaded, beside the rest of the screen", async () => {
      expect.assertions(2);

      show("owner", { [ENGAGEMENT]: json(500, { code: "internal", message: "down" }) });
      const fading = await region(m.insights_fading_title());

      await expect(
        within(fading).findByText(m.insights_list_failed(), undefined, { timeout: 4000 }),
      ).resolves.toBeDefined();
      expect(screen.getByRole("figure", { name: m.insights_chart_label() })).toBeDefined();
    });
  });

  describe("in a studio with no signals", () => {
    it("explains personal links and leads to the clients", async () => {
      expect.assertions(3);

      show("owner", { [OVERVIEW]: json(200, QUIET) });

      await expect(screen.findByRole("heading", { level: 2, name: m.insights_empty_title() })).resolves.toBeDefined();
      expect(screen.getByText(m.insights_empty_body())).toBeDefined();
      expect(screen.getByRole("link", { name: m.insights_empty_action() }).getAttribute("href")).toBe("/app/clients");
    });

    it("draws no chart and no table, and asks for the requests but for no list", async () => {
      expect.assertions(3);

      const seen = show("owner", { [OVERVIEW]: json(200, QUIET) });
      await screen.findByRole("heading", { level: 2, name: m.insights_empty_title() });

      expect(screen.queryByRole("figure", { name: m.insights_chart_label() })).toBeNull();
      expect(screen.queryByRole("table")).toBeNull();
      expect(seen.map(({ key }) => key)).toStrictEqual([REQUESTS, OVERVIEW]);
    });

    it("says the statuses were never worked out when `computedAt` is null", async () => {
      expect.assertions(1);

      show("owner", { [OVERVIEW]: json(200, QUIET) });

      await expect(screen.findByText(m.insights_not_computed())).resolves.toBeDefined();
    });
  });

  it("says the insights could not be loaded", async () => {
    expect.assertions(2);

    show("owner", { [OVERVIEW]: json(403, { code: "forbidden_for_guest", message: "no" }) });

    await expect(screen.findByText(m.insights_failed())).resolves.toBeDefined();
    expect(screen.queryByRole("figure", { name: m.insights_chart_label() })).toBeNull();
  });

  it("tells a guest the insights are not theirs, and asks the API for nothing", async () => {
    expect.assertions(3);

    const seen = show("guest");

    await expect(screen.findByText(m.forbidden_for_guest())).resolves.toBeDefined();
    expect(screen.getByRole("heading", { level: 1, name: m.insights_title() })).toBeDefined();
    expect(seen).toStrictEqual([]);
  });
});
