import { act, cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { bodies } from "@/features/agenda/agendaHarness.ts";
import { m } from "@/paraglide/messages.js";
import type { Handler, SeenRequest } from "@/testing/stubApi.ts";
import { json, onceThen } from "@/testing/stubApi.ts";

import {
  box,
  card,
  CONNECTED,
  MAIN,
  openCard,
  PRIVATE,
  READ_CALENDAR,
  READ_LIST,
  save,
  SAVE_CHOICE,
  toggle,
} from "./calendarHarness.ts";
import { useLookAgain } from "./useLookAgain.ts";

const NOW = new Date("2027-01-04T10:06:00Z");
const SECOND_MS = 1000;
const LOOKS = 12;
/** More than the minute that it looks for. */
const LONG = 75;
const BACK = "?calendar=connected";

const { lastReadAt: _read, ...UNREAD } = CONNECTED;
const MAKING = { ...CONNECTED, calendarReady: false };

/** Lets the page's own seconds go by, one after the other, so that the answers come in between. */
async function pass(seconds: number): Promise<void> {
  for (let second = 0; second < seconds; second += 1) {
    // oxlint-disable-next-line no-await-in-loop -- one second after the other
    await act(async () => {
      await vi.advanceTimersByTimeAsync(SECOND_MS);
    });
  }
}

function reads(seen: readonly SeenRequest[]): number {
  return bodies(seen, READ_CALENDAR).length;
}

/** Answers with what `now` is at the time. */
function current(now: { answer: Handler }): Handler {
  return (request) => now.answer(request);
}

describe(useLookAgain, () => {
  beforeEach(() => {
    vi.useFakeTimers({
      toFake: ["Date", "setTimeout", "clearTimeout", "setInterval", "clearInterval"],
      now: NOW,
      shouldAdvanceTime: true,
    });
  });

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("sees by itself when what was being made is there, and stops", async () => {
    expect.assertions(3);

    const now = { answer: json(200, MAKING) };
    const { seen } = openCard(MAKING, { search: BACK, routes: { [READ_CALENDAR]: current(now) } });

    await expect(screen.findByText(m.calendar_making())).resolves.toBeDefined();

    now.answer = json(200, { ...CONNECTED, lastReadAt: "2027-01-04T10:06:02Z" });
    await pass(6);

    expect(screen.queryByText(m.calendar_making())).toBeNull();

    const before = reads(seen);
    await pass(LONG);

    expect(reads(seen)).toBe(before);
  });

  it("looks for a minute and no more, when nothing comes", async () => {
    expect.assertions(3);

    const { seen } = openCard(MAKING, { search: BACK });
    await screen.findByText(m.calendar_making());
    const first = reads(seen);
    await pass(LONG);
    const after = reads(seen);

    expect(after - first).toBeGreaterThan(LOOKS - 3);
    expect(after - first).toBeLessThanOrEqual(LOOKS);

    await pass(LONG);

    expect(reads(seen)).toBe(after);
  });

  it("looks for a minute and no more, when every read after the first fails", async () => {
    expect.assertions(4);

    const { seen } = openCard(MAKING, {
      search: BACK,
      routes: { [READ_CALENDAR]: onceThen(json(200, MAKING), json(500, {})) },
    });
    await screen.findByText(m.calendar_making());
    await pass(LONG);
    const after = reads(seen);
    await pass(LONG);

    expect(after).toBeGreaterThan(2);
    // The first one, and the looks: a look that fails is not tried twice.
    expect(after).toBeLessThanOrEqual(1 + LOOKS);
    expect(reads(seen)).toBe(after);
    // What was known stays: a look that fails is no news.
    expect(screen.getByText(m.calendar_making())).toBeDefined();
  });

  it("does not look on a visit where nothing began", async () => {
    expect.assertions(1);

    const { seen } = openCard(MAKING);
    await screen.findByText(m.calendar_making());
    const first = reads(seen);
    await pass(LONG);

    expect(reads(seen)).toBe(first);
  });

  it("does not wait for a reading when no calendar is chosen", async () => {
    expect.assertions(1);

    const { seen } = openCard(UNREAD, {
      search: BACK,
      routes: { [READ_LIST]: json(200, { items: [{ ...MAIN, selected: false }] }) },
    });
    await screen.findByText(m.calendar_none_chosen());
    const first = reads(seen);
    await pass(LONG);

    expect(reads(seen)).toBe(first);
  });

  it("starts again at a save, after its minute is over", async () => {
    expect.assertions(2);

    const now = { answer: json(200, UNREAD) };
    openCard(UNREAD, {
      search: BACK,
      routes: { [READ_CALENDAR]: current(now), [SAVE_CHOICE]: json(200, UNREAD) },
    });
    await box("Principal");
    await pass(LONG);
    await toggle("Pessoal");
    await save();
    await screen.findByText(m.calendar_choice_saved());

    expect(screen.getByText(m.calendar_never_read())).toBeDefined();

    now.answer = json(200, CONNECTED);
    await pass(6);

    expect(screen.queryByText(m.calendar_never_read())).toBeNull();
  });

  it("looks after a save with an older reading too, names what cannot be read, and stops at a new reading", async () => {
    expect.assertions(4);

    const now = { answer: json(200, CONNECTED) };
    const { seen } = openCard(CONNECTED, {
      routes: { [READ_CALENDAR]: current(now), [SAVE_CHOICE]: json(200, CONNECTED) },
    });
    await toggle("Pessoal");
    await save();
    await screen.findByText(m.calendar_choice_saved());
    const first = reads(seen);
    await pass(11);

    expect(reads(seen)).toBe(first + 2);

    now.answer = json(200, { ...CONNECTED, lastReadAt: "2027-01-04T10:06:20Z", unreadable: [PRIVATE.id] });
    await pass(6);

    expect(screen.getByText(m.calendar_unreadable({ calendar: "“Pessoal”" }))).toBeDefined();
    expect(screen.getByText(m.calendar_choice_saved())).toBeDefined();

    const before = reads(seen);
    await pass(LONG);

    expect(reads(seen)).toBe(before);
  });

  it("does not wait for a reading after a save that chose none", async () => {
    expect.assertions(1);

    const { seen } = openCard(CONNECTED, { routes: { [SAVE_CHOICE]: json(200, UNREAD) } });
    await toggle("Principal");
    await save();
    await screen.findByText(m.calendar_none_chosen());
    const first = reads(seen);
    await pass(LONG);

    expect(reads(seen)).toBe(first);
  });

  it("leaves alone what is being ticked, the focus and what was announced", async () => {
    expect.assertions(5);

    const { seen } = openCard(MAKING, { search: BACK });
    const said = await screen.findByText(m.calendar_said_connected());
    await toggle("Pessoal");
    const ticked = await box("Pessoal");
    ticked.focus();
    const first = reads(seen);
    await pass(16);

    expect(reads(seen)).toBeGreaterThan(first);
    expect(ticked.getAttribute("aria-checked")).toBe("true");
    expect(document.activeElement).toBe(ticked);
    // The same element, not said a second time; and the calendars were not asked for again.
    expect(said.isConnected).toBe(true);
    expect(bodies(seen, READ_LIST).length).toBeLessThanOrEqual(2);
  });

  it("rechecks the session when a look finds it gone, and stops", async () => {
    expect.hasAssertions();

    const { queryClient, seen } = openCard(MAKING, {
      search: BACK,
      routes: { [READ_CALENDAR]: onceThen(json(200, MAKING), json(401, { code: "unauthenticated", message: "" })) },
    });
    queryClient.setQueryData(["me"], { status: "signed-out" });
    await card();
    await pass(6);
    await waitFor(() => {
      expect(queryClient.getQueryState(["me"])?.isInvalidated).toBe(true);
    });
    const after = reads(seen);
    await pass(LONG);

    expect(reads(seen)).toBe(after);
  });
});
