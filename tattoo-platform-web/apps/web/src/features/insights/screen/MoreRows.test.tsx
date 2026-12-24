import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import { insightsPageAs } from "./insightsHarness.tsx";
import { MoreRows } from "./MoreRows.tsx";
import { BRUNO, BUSY } from "./overviewFixtures.ts";
import { FIRST_ROWS } from "./useFirstRows.ts";

const NAMES = ["Ana", "Bruno", "Carla", "Duarte", "Eva", "Filipe", "Gil"];
const [STYLE] = BUSY.topStyles;
const [POST] = BUSY.topPosts;

function client(name: string): typeof BRUNO {
  return { ...BRUNO, clientId: name, name };
}

/** The insights screen with `count` rows in every list. */
function show(count: number): void {
  const names = NAMES.slice(0, count);
  stubApi({
    "GET /insights/overview": json(200, {
      ...BUSY,
      topStyles: names.map((name) => ({ ...STYLE, styleId: name, name })),
      topPosts: names.map((name) => ({ ...POST, postId: name, title: name })),
    }),
    "GET /insights/engagement": json(200, { items: names.map((name) => client(name)) }),
    "GET /posts": json(200, { items: [], total: 0 }),
  });
  renderRoutes({ "/app/insights": insightsPageAs("owner") }, "/app/insights");
}

function bodyRows(list: HTMLElement): number {
  return within(list).getAllByRole("row").length - 1;
}

describe(MoreRows, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it.each([
    ["fading", () => m.insights_fading_title()],
    ["most", () => m.insights_most_title()],
    ["least", () => m.insights_least_title()],
    ["styles", () => m.insights_styles_title()],
    ["posts", () => m.insights_posts_title()],
  ] as const)("opens and closes the rest of the %s list, named after it", async (_list, title) => {
    expect.assertions(5);

    show(NAMES.length);
    const list = await screen.findByRole("region", { name: title() });
    const more = await within(list).findByRole("button", { name: `${m.insights_more()} ${title()}` });

    expect(bodyRows(list)).toBe(FIRST_ROWS);
    expect(more.getAttribute("aria-expanded")).toBe("false");

    fireEvent.click(more);

    expect(bodyRows(list)).toBe(NAMES.length);
    expect([more.getAttribute("aria-expanded"), more.textContent]).toStrictEqual(["true", m.insights_less()]);

    fireEvent.click(more);

    expect(bodyRows(list)).toBe(FIRST_ROWS);
  });

  it("is not there when the first rows are all of them", async () => {
    expect.assertions(2);

    show(FIRST_ROWS);
    const list = await screen.findByRole("region", { name: m.insights_most_title() });
    await within(list).findByRole("table");

    expect(bodyRows(list)).toBe(FIRST_ROWS);
    expect(within(list).queryByRole("button", { name: `${m.insights_more()} ${m.insights_most_title()}` })).toBeNull();
  });
});
