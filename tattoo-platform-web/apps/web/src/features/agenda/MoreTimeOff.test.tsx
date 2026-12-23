import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Handler, SeenRequest } from "@/testing/stubApi.ts";
import { json } from "@/testing/stubApi.ts";

import { AGENDA, HOLIDAY } from "./agendaFixtures.ts";
import { plain, press, rangeOf } from "./agendaHarness.ts";
import { MoreTimeOff } from "./MoreTimeOff.tsx";
import {
  ADD_BLOCK,
  agendaWith,
  DAY_MS,
  ONLY_OWN,
  pinClock,
  READ_AGENDA,
  show,
  typeTimeOff,
} from "./settingsHarness.ts";
import { formatBlock } from "./timeOffForm.ts";

const AFTER_A_RETRY = { timeout: 3000 };

/** Over the first edge, midnight before 15 February in the studio: both windows have it. */
const ACROSS = {
  ...HOLIDAY,
  id: "50000000-0000-4000-8000-000000000003",
  startsAt: "2027-02-13T09:00:00Z",
  endsAt: "2027-02-20T09:00:00Z",
  note: "Convenção",
};
const EASTER = {
  ...HOLIDAY,
  id: "50000000-0000-4000-8000-000000000004",
  startsAt: "2027-03-25T09:00:00Z",
  endsAt: "2027-03-27T09:00:00Z",
  note: "Páscoa",
};
const SUMMER = {
  ...HOLIDAY,
  id: "50000000-0000-4000-8000-000000000005",
  startsAt: "2027-04-20T09:00:00Z",
  endsAt: "2027-04-22T09:00:00Z",
  note: "Praia",
};
const ALL = [HOLIDAY, ACROSS, EASTER, SUMMER];
const NOTES = ["Dentista", "Convenção", "Páscoa", "Praia"];

function upTo(day: string): string {
  return m.agenda_time_off_until({ day });
}

/** The notes listed, in order. */
function notes(): (string | undefined)[] {
  const rows = within(screen.getByRole("list", { name: m.agenda_time_off() })).getAllByRole("listitem");
  return rows.map((row) => NOTES.find((note) => within(row).queryByText(note) !== null));
}

/** From when, and for how many days, each read of the agenda asked. */
function rangesAsked(seen: readonly SeenRequest[]): { from: string | null; days: number }[] {
  return seen
    .filter(({ key }) => key === READ_AGENDA)
    .map(({ query }) => ({ from: new URLSearchParams(query).get("from"), days: rangeOf(query) / DAY_MS }));
}

async function waitForGone(text: string): Promise<void> {
  await waitFor(() => {
    if (screen.queryByText(text) !== null) {
      throw new Error(`${text} is still listed`);
    }
  });
}

async function more(): Promise<void> {
  fireEvent.click(await screen.findByRole("button", { name: m.agenda_time_off_more() }));
}

describe(MoreTimeOff, () => {
  beforeEach(() => {
    pinClock();
  });

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("shows six more weeks each time, says up to when, and lists what crosses an edge once", async () => {
    expect.assertions(5);

    const seen = show("owner", { ...ONLY_OWN, [READ_AGENDA]: agendaWith(ALL) });
    await screen.findByText(upTo("14 de fevereiro de 2027"));

    expect(notes()).toStrictEqual(["Dentista", "Convenção"]);

    await more();

    await expect(screen.findByText(upTo("28 de março de 2027"))).resolves.toBeDefined();
    expect(notes()).toStrictEqual(["Dentista", "Convenção", "Páscoa"]);

    await more();
    await screen.findByText("Praia");

    expect(notes()).toStrictEqual(["Dentista", "Convenção", "Páscoa", "Praia"]);

    // Each window starts where the days shown end, at the studio's midnight, over the change of the clocks too.
    expect(rangesAsked(seen)).toStrictEqual([
      { from: "2027-01-04T09:00:00.000Z", days: 42 },
      { from: "2027-02-14T23:00:00.000Z", days: 42 },
      { from: "2027-03-28T22:00:00.000Z", days: 42 },
    ]);
  });

  it("lists nothing of the day after the last one it names", async () => {
    expect.assertions(2);

    const morning = { ...ACROSS, startsAt: "2027-02-15T08:00:00Z" };
    show("owner", { ...ONLY_OWN, [READ_AGENDA]: agendaWith([HOLIDAY, morning]) });
    await screen.findByText("Dentista");

    expect(screen.queryByText("Convenção")).toBeNull();

    await more();

    await expect(screen.findByText("Convenção")).resolves.toBeDefined();
  });

  it("gives focus to the first one added, and leaves it on the button when there is none", async () => {
    expect.hasAssertions();

    show("owner", { ...ONLY_OWN, [READ_AGENDA]: agendaWith([HOLIDAY, EASTER]) });
    await more();
    await screen.findByText("Páscoa");

    await waitFor(() => {
      expect(document.activeElement?.textContent).toContain("Páscoa");
    });

    const button = screen.getByRole("button", { name: m.agenda_time_off_more() });
    button.focus();
    fireEvent.click(button);
    await screen.findByText(upTo("9 de maio de 2027"));

    expect(document.activeElement).toBe(button);
  });

  it("keeps what is listed when more could not be loaded, and tries again with the same button", async () => {
    expect.assertions(5);

    const working = agendaWith([HOLIDAY, EASTER]);
    let answer: Handler = working;
    show("owner", { ...ONLY_OWN, [READ_AGENDA]: (request) => answer(request) });
    const button = await screen.findByRole("button", { name: m.agenda_time_off_more() });
    answer = json(500, {});
    fireEvent.click(button);
    const alert = await screen.findByRole("alert", undefined, AFTER_A_RETRY);

    expect(alert.textContent).toBe(m.agenda_time_off_more_failed());
    expect(screen.getByText("Dentista")).toBeDefined();
    expect(button.textContent).toBe(m.common_retry());

    answer = working;
    fireEvent.click(button);

    await expect(screen.findByText("Páscoa")).resolves.toBeDefined();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("confirms one added past what is shown, and the button leads to it, where it can be removed", async () => {
    expect.assertions(4);

    let stored = [HOLIDAY];
    const seen = show("owner", {
      ...ONLY_OWN,
      [READ_AGENDA]: (request) => agendaWith(stored)(request),
      [ADD_BLOCK]: () => {
        stored = [HOLIDAY, EASTER];
        return Response.json(EASTER, { status: 201 });
      },
      [`DELETE /agenda/busy-blocks/${EASTER.id}`]: () => {
        stored = [HOLIDAY];
        return new Response(undefined, { status: 204 });
      },
    });
    await screen.findByLabelText(m.agenda_time_off_start_day());
    typeTimeOff();
    press(m.agenda_time_off_add());
    const easter = formatBlock(EASTER, AGENDA.timeZone);
    const name = m.agenda_time_off_remove_named({ when: easter });
    const said = m.agenda_time_off_added({ when: easter });

    await expect(screen.findByText(plain(said))).resolves.toBeDefined();
    expect(screen.queryByText("Páscoa")).toBeNull();

    await more();
    fireEvent.click(await screen.findByRole("button", { name }));
    await waitForGone("Páscoa");

    expect(screen.getByText("Dentista")).toBeDefined();
    expect(seen.some(({ key }) => key.startsWith("DELETE"))).toBe(true);
  });

  it("lets an assistant look further too", async () => {
    expect.assertions(1);

    show("assistant", { ...ONLY_OWN, [READ_AGENDA]: agendaWith([EASTER]) });
    await more();

    await expect(screen.findByText("Páscoa")).resolves.toBeDefined();
  });
});
