import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Handler } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { insightsPageAs } from "./insightsHarness.tsx";
import { NO_REQUESTS, QUIET } from "./overviewFixtures.ts";
import { SIX_REQUESTS } from "./requestsFixtures.ts";
import { RequestsSection } from "./RequestsSection.tsx";

/** The section as staff see it, in a studio whose clients have done nothing yet. */
function show(requests: Handler): Promise<HTMLElement> {
  stubApi({ "GET /insights/requests": requests, "GET /insights/overview": json(200, QUIET) });
  renderRoutes({ "/app/insights": insightsPageAs("artist") }, "/app/insights");
  return screen.findByRole("region", { name: m.insights_requests_title() });
}

async function rows(section: HTMLElement, title: string): Promise<string[][]> {
  const part = await within(section).findByRole("region", { name: title });
  return within(part)
    .getAllByRole("row")
    .slice(1)
    .map((row) =>
      within(row)
        .getAllByRole("cell")
        .map((cell) => cell.textContent),
    );
}

describe(RequestsSection, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("splits the requests by month, source and style, and names the ones that did not say", async () => {
    expect.assertions(3);

    const section = await show(json(200, SIX_REQUESTS));

    await expect(rows(section, m.insights_requests_by_month())).resolves.toStrictEqual([
      ["dezembro de 2026", "5", "3", "1"],
      ["novembro de 2026", "0", "0", "0"],
      ["outubro de 2026", "1", "1", "1"],
    ]);
    await expect(rows(section, m.insights_requests_by_source())).resolves.toStrictEqual([
      [m.client_source_instagram(), "4", "3", "2"],
      [m.insights_requests_no_source(), "2", "1", "0"],
    ]);
    await expect(rows(section, m.insights_requests_by_style())).resolves.toStrictEqual([
      ["Fine line", "5", "3", "2"],
      [m.insights_requests_no_style(), "1", "1", "0"],
    ]);
  });

  it("shows five zones, and the rest on the press", async () => {
    expect.assertions(2);

    const section = await show(json(200, SIX_REQUESTS));
    const title = m.insights_requests_by_zone();

    await expect(rows(section, title)).resolves.toHaveLength(5);

    fireEvent.click(within(section).getByRole("button", { name: `${m.insights_more()} ${title}` }));

    await expect(rows(section, title)).resolves.toHaveLength(6);
  });

  it("says how many wait, with a way to them, and how long a reply takes", async () => {
    expect.assertions(4);

    const section = await show(json(200, SIX_REQUESTS));
    const open = await within(section).findByRole("link", { name: m.insights_requests_waiting_open() });

    expect(open.getAttribute("href")).toBe("/app/intakes");
    expect(within(section).getByText(m.insights_requests_waiting()).nextElementSibling?.textContent).toBe("2");
    expect(within(section).getByText("5 horas")).toBeDefined();
    expect(within(section).getByText(m.insights_requests_reply_many({ count: "4" }))).toBeDefined();
  });

  it("shows a request older than a year that still waits, without empty tables", async () => {
    expect.assertions(3);

    const section = await show(json(200, { ...NO_REQUESTS, waiting: 1 }));

    await expect(
      within(section).findByRole("link", { name: m.insights_requests_waiting_open() }),
    ).resolves.toBeDefined();
    expect(within(section).getByText(m.insights_requests_reply_none())).toBeDefined();
    expect(within(section).queryByRole("table")).toBeNull();
  });

  it("says what will come in a studio with no request, and leads to the form", async () => {
    expect.assertions(3);

    const section = await show(json(200, NO_REQUESTS));

    await expect(within(section).findByText(m.insights_requests_empty())).resolves.toBeDefined();
    expect(within(section).getByRole("link", { name: m.inbox_form_link() }).getAttribute("href")).toMatch(
      /^\/[\w-]+\/intake$/u,
    );
    expect(within(section).queryByRole("table")).toBeNull();
  });

  it("says its numbers could not be loaded, beside the rest of the screen", async () => {
    expect.assertions(2);

    const section = await show(json(403, { code: "forbidden", message: "no" }));

    await expect(within(section).findByText(m.insights_requests_failed())).resolves.toBeDefined();
    await expect(screen.findByRole("heading", { name: m.insights_empty_title() })).resolves.toBeDefined();
  });
});
