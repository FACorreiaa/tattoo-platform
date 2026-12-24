import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { setHostZone } from "@/testing/hostZone.ts";
import { json } from "@/testing/stubApi.ts";

import { BY_QUOTE, LEONOR, RUI, SLOTS, STUDIO_NAME } from "./bookingFixtures.ts";
import {
  BOOKING,
  chips,
  choose,
  chooseTime,
  focused,
  offer,
  openForm,
  press,
  reads,
  refuse,
  settle,
  setUp,
  SLOTS_READ,
  tearDown,
  title,
  turning,
  zoneNote,
} from "./bookingHarness.ts";
import { BookPage } from "./BookPage.tsx";

function closedTitle(): string {
  return m.book_closed_title({ studio: STUDIO_NAME });
}

/** Free times in the first weeks and in the last ones a studio can have, and none in between. */
function onlyFirstAndLast({ url }: Request): Response {
  const byPeriod = new Map([
    ["2027-01-04", SLOTS],
    ["2027-03-07", ["2027-03-09T10:00:00Z"]],
  ]);
  return Response.json({ slots: byPeriod.get(new URL(url).searchParams.get("from") ?? "") ?? [] });
}

function onlyRui({ url }: Request): Response {
  return Response.json({ slots: url.includes(RUI.id) ? SLOTS : [] });
}

describe(BookPage, () => {
  beforeEach(setUp);

  afterEach(tearDown);

  it("shows the studio's times to a browser in New York, and says whose they are", async () => {
    expect.assertions(3);

    setHostZone("America/New_York");
    // Eleven at night in New York on the third: already the fourth in Lisbon.
    vi.setSystemTime("2027-01-04T04:00:00Z");
    const seen = await openForm();
    chooseTime();

    expect(reads(seen)[0]).toBe("2027-01-04");
    expect(chips(m.book_time_label())).toStrictEqual(["10:00", "11:00"]);
    expect(screen.getByText(zoneNote())).toBeDefined();
  });

  it("says nothing of zones to a browser in the studio's", async () => {
    expect.assertions(1);

    await openForm();

    expect(screen.queryByText(zoneNote())).toBeNull();
  });

  it("asks who with only when there is more than one artist", async () => {
    expect.assertions(4);

    const seen = await openForm({ [BOOKING]: offer({ artists: [LEONOR, RUI] }) });

    expect(chips(m.book_artist_label())).toStrictEqual(["Leonor Vaz", "Rui Pena"]);
    expect(reads(seen)).toStrictEqual([]);

    choose(m.book_artist_label(), "Rui Pena");
    await settle();

    expect(seen.find(({ key }) => key === SLOTS_READ)?.query).toContain(RUI.id);

    cleanup();
    await openForm();

    expect(chips(m.book_artist_label())).toStrictEqual([]);
  });

  it.each([
    ["no service", { search: "?service=none", answer: offer(), says: () => m.book_service_gone_title() }],
    ["an unknown service", { search: "?service=x", answer: offer(), says: () => m.book_service_gone_title() }],
    [
      "a service by quote",
      { search: `?service=${BY_QUOTE.id}`, answer: offer(), says: () => m.book_service_gone_title() },
    ],
    ["a closed studio", { search: "", answer: offer({ open: false, artists: [] }), says: closedTitle }],
    ["no artist left", { search: "", answer: offer({ artists: [] }), says: closedTitle }],
  ])("says so and shows the way back, with no form, for %s", async (_what, { search, answer, says }) => {
    expect.assertions(4);

    const seen = await openForm({ [BOOKING]: answer }, search);

    expect(title()).toBe(says());
    expect(screen.getByRole("link", { name: m.post_back({ studio: STUDIO_NAME }) }).getAttribute("href")).toBe("/demo");
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(reads(seen)).toStrictEqual([]);
  });

  it("says there is no such studio, or that it could not be opened, with a way to try again", async () => {
    expect.assertions(2);

    await openForm({ [BOOKING]: refuse(404, "studio_not_found") });

    expect(title()).toBe(m.studio_not_found_title());

    cleanup();
    const booking = turning(refuse(500, "internal"));
    await openForm({ [BOOKING]: booking.handler });
    booking.turn(offer());
    await press(m.common_retry());

    expect(title()).toBe(m.book_title({ service: "Fine line" }));
  });

  it("looks as far as the longest horizon a studio can have on one press, and says that there is no time at all", async () => {
    expect.assertions(5);

    const seen = await openForm({ [SLOTS_READ]: json(200, { slots: [] }) });

    expect(screen.getByText(m.book_slots_none_until({ date: "quarta-feira, 3 de fevereiro" }))).toBeDefined();

    await press(m.book_more_days());

    expect(reads(seen)).toStrictEqual(["2027-01-04", "2027-02-04", "2027-03-07"]);
    expect(seen.find(({ key }) => key === SLOTS_READ)?.query).toContain("days=31");
    expect(focused()).toBe(m.book_slots_none());
    expect(screen.queryByRole("button", { name: m.book_more_days() })).toBeNull();
  });

  it("asks for a quote instead of who asks when there is no time at all, unless another artist has one", async () => {
    expect.assertions(5);

    await openForm({
      [BOOKING]: offer({ artists: [LEONOR, RUI] }),
      [SLOTS_READ]: onlyRui,
    });
    choose(m.book_artist_label(), "Leonor Vaz");
    await settle();

    // So far only the first weeks have none.
    expect(screen.queryByRole("button", { name: m.book_submit() })).not.toBeNull();

    await press(m.book_more_days());

    expect(screen.queryByRole("link", { name: m.intake_ask() })?.getAttribute("href")).toBe("/demo/intake");
    expect(screen.queryByRole("button", { name: m.book_submit() })).toBeNull();
    expect(screen.queryByRole("textbox")).toBeNull();

    choose(m.book_artist_label(), "Rui Pena");
    await settle();

    expect(screen.queryByRole("button", { name: m.book_submit() })).not.toBeNull();
  });

  it("shows a new day on one press, though the weeks in between have none", async () => {
    expect.assertions(2);

    await openForm({ [SLOTS_READ]: onlyFirstAndLast });

    expect(chips(m.book_day_label())).toHaveLength(2);

    await press(m.book_more_days());

    expect(chips(m.book_day_label())).toHaveLength(3);
  });

  it("says that there are no more days on the press that finds none", async () => {
    expect.assertions(2);

    await openForm();
    await press(m.book_more_days());

    expect(chips(m.book_day_label())).toHaveLength(2);
    expect(focused()).toBe(m.book_slots_no_more());
  });

  it("says which times could not be loaded, and why, with a way to try again", async () => {
    expect.assertions(4);

    const slots = turning(refuse(429, "too_many_requests"));
    await openForm({ [SLOTS_READ]: slots.handler });

    expect(screen.getByText(m.book_slots_too_many())).toBeDefined();

    slots.turn(json(200, { slots: SLOTS }));
    screen.getByRole("button", { name: m.common_retry() }).focus();
    await press(m.common_retry());

    expect(chips(m.book_day_label())).toHaveLength(2);
    // The button that was pressed is still there, for more days.
    expect(focused()).toBe(m.book_more_days());

    cleanup();
    await openForm({ [SLOTS_READ]: refuse(500, "internal") });

    expect(screen.getByText(m.book_slots_failed())).toBeDefined();
  });
});
