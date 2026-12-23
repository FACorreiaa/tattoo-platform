import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Handler } from "@/testing/stubApi.ts";
import { empty, json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { image, page, summary } from "./intakesFixtures.ts";
import { openIntakes } from "./intakesHarness.ts";

const LIST = "GET /intakes";
/** A failed request is sent once more, a second later, before the page says so. */
const AFTER_A_RETRY = { timeout: 3000 };
const RITA = summary("Rita Nova");
const RUI = summary("Rui Respondido", { status: "replied" });
const NEW_PAGE = page([RITA], { new: 1 });
const FAILS = empty(500);
const READY = json(200, NEW_PAGE);
const FIRST_PAGE = page([summary("Primeira")], { new: 2 }, "next-page");
const LAST_PAGE = page([summary("Segunda")], { new: 2 });

/** Answers each status with its own page. */
function byStatus(pages: Readonly<Record<string, ReturnType<typeof page>>>): Handler {
  return (request) => Response.json(pages[new URL(request.url).searchParams.get("status") ?? ""] ?? page([]));
}

/** Answers each query string with its own page. */
function byQuery(pages: Readonly<Record<string, ReturnType<typeof page>>>): Handler {
  return (request) => Response.json(pages[new URL(request.url).search] ?? page([]));
}

function clean(): void {
  cleanup();
  vi.unstubAllGlobals();
}

describe("the inbox", () => {
  afterEach(clean);

  it("lists the new leads, each as one link", async () => {
    expect.assertions(4);

    const items = [
      summary("Rita Visitante", { styleName: "Fineline", thumbnail: image("one") }),
      summary("Rui Sem Estilo"),
    ];
    const seen = stubApi({ [LIST]: json(200, page(items, { new: 2 })) });
    openIntakes("/app/intakes");
    const rows = await screen.findAllByRole("listitem");
    const [first, second] = rows;

    expect(rows).toHaveLength(2);
    expect(first?.querySelector("a")?.textContent).toBe(
      `Rita VisitanteFineline · ${m.intake_zone_ribs()} · ~12,5\u00A0cmhoje`,
    );
    expect(second?.textContent).toBe(`Rui Sem Estilo${m.intake_zone_ribs()} · ~12,5\u00A0cmhoje`);
    expect(seen.map(({ query }) => query)).toStrictEqual(["?status=new"]);
  });

  it("shows a placeholder, and no broken image, without a thumbnail", async () => {
    expect.assertions(1);

    stubApi({ [LIST]: json(200, NEW_PAGE) });
    openIntakes("/app/intakes");
    await screen.findByRole("listitem");

    expect(document.querySelector("li img")).toBeNull();
  });

  it("filters by status in the address, with the count of each", async () => {
    expect.assertions(4);

    const counts = { new: 1, replied: 12 };
    stubApi({
      [LIST]: byStatus({
        new: page([RITA], counts),
        replied: page([RUI], counts),
      }),
    });
    const { history } = openIntakes("/app/intakes");
    await screen.findByText("Rita Nova");
    const filter = screen.getByRole("radiogroup", { name: m.inbox_filter_label() });

    expect(
      within(filter)
        .getAllByRole("radio")
        .map((option) => option.textContent),
    ).toStrictEqual([
      `${m.inbox_filter_new()} 1`,
      `${m.inbox_filter_replied()} 12`,
      `${m.inbox_filter_booked()} 0`,
      `${m.inbox_filter_archived()} 0`,
    ]);

    fireEvent.click(within(filter).getByRole("radio", { name: /Respondidos/u }));
    const row = await screen.findByRole("link", { name: /Rui Respondido/u });

    expect(history.location.href).toBe("/app/intakes?status=replied");
    expect(row.getAttribute("href")).toBe("/app/intakes/id-Rui-Respondido?status=replied");

    history.back();

    await expect(screen.findByText("Rita Nova")).resolves.toBeDefined();
  });

  it("opens on new leads for a status it does not know", async () => {
    expect.assertions(1);

    const seen = stubApi({ [LIST]: json(200, NEW_PAGE) });
    openIntakes("/app/intakes?status=lost");
    await screen.findByText("Rita Nova");

    expect(seen.map(({ query }) => query)).toStrictEqual(["?status=new"]);
  });

  it("says where requests come from, with the form, only to a studio with none at all", async () => {
    expect.assertions(2);

    stubApi({ [LIST]: json(200, page([])) });
    openIntakes("/app/intakes");
    await screen.findByText(m.inbox_empty());

    expect(screen.getByRole("link", { name: m.inbox_form_link() }).getAttribute("href")).toBe("/demo/intake");
    expect(screen.queryByText(m.inbox_empty_filter())).toBeNull();
  });

  it("says that a filter is empty when there are other leads", async () => {
    expect.assertions(1);

    stubApi({ [LIST]: json(200, page([], { archived: 3 })) });
    openIntakes("/app/intakes");
    await screen.findByText(m.inbox_empty_filter());

    expect(screen.queryByText(m.inbox_empty())).toBeNull();
  });

  it("offers to try again when it cannot be loaded", async () => {
    expect.assertions(1);

    stubApi({ [LIST]: onceThen(FAILS, onceThen(FAILS, READY)) });
    openIntakes("/app/intakes");
    await screen.findByText(m.inbox_failed(), {}, AFTER_A_RETRY);
    fireEvent.click(screen.getByRole("button", { name: m.common_retry() }));

    await expect(screen.findByText("Rita Nova")).resolves.toBeDefined();
  });

  it("asks nothing for a guest", async () => {
    expect.assertions(2);

    const seen = stubApi({});
    openIntakes("/app/intakes", "guest");

    await expect(screen.findByText(m.forbidden_for_guest())).resolves.toBeDefined();

    expect(seen).toStrictEqual([]);
  });
});

describe("more leads", () => {
  afterEach(clean);

  it("are added in place, with focus on the first of them, until the last page", async () => {
    expect.assertions(4);

    const seen = stubApi({
      [LIST]: onceThen(json(200, FIRST_PAGE), json(200, LAST_PAGE)),
    });
    openIntakes("/app/intakes");
    fireEvent.click(await screen.findByRole("button", { name: m.inbox_more() }));
    const added = await screen.findByRole("link", { name: /Segunda/u });

    expect(screen.getAllByRole("listitem")).toHaveLength(2);
    expect(seen.at(-1)?.query).toBe("?status=new&cursor=next-page");
    expect(screen.queryByRole("button", { name: m.inbox_more() })).toBeNull();

    expect(document.activeElement).toBe(added);
  });

  it("take focus once, and not when the filter comes back to them", async () => {
    expect.assertions(2);

    stubApi({
      [LIST]: byQuery({
        "?status=new": FIRST_PAGE,
        "?status=new&cursor=next-page": LAST_PAGE,
        "?status=replied": page([RUI], { new: 2, replied: 1 }),
      }),
    });
    openIntakes("/app/intakes");
    fireEvent.click(await screen.findByRole("button", { name: m.inbox_more() }));
    const added = await screen.findByRole("link", { name: /Segunda/u });

    expect(document.activeElement).toBe(added);

    fireEvent.click(screen.getByRole("radio", { name: /Respondidos/u }));
    await screen.findByText("Rui Respondido");
    const back = screen.getByRole("radio", { name: /Novos/u });
    back.focus();
    fireEvent.click(back);
    await screen.findByRole("link", { name: /Segunda/u });

    expect(document.activeElement).toBe(back);
  });

  it("can be asked for again when they do not come, and nothing shown is lost", async () => {
    expect.assertions(3);

    stubApi({ [LIST]: onceThen(json(200, FIRST_PAGE), empty(500)) });
    openIntakes("/app/intakes");
    fireEvent.click(await screen.findByRole("button", { name: m.inbox_more() }));

    const alert = await screen.findByRole("alert", {}, AFTER_A_RETRY);

    expect(alert.textContent).toBe(m.inbox_more_failed());

    expect(screen.getByText("Primeira")).toBeDefined();
    expect(screen.getByRole("button", { name: m.inbox_more() })).toBeDefined();
  });
});
