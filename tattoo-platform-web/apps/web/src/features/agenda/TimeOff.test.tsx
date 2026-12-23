import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { typeDate } from "@/testing/dateField.ts";
import { empty, json, onceThen } from "@/testing/stubApi.ts";

import { AGENDA, HOLIDAY, OWN } from "./agendaFixtures.ts";
import { bodies, errorOf, plain, press, rangeOf } from "./agendaHarness.ts";
import {
  READ_AGENDA,
  pinClock,
  when,
  ADD_BLOCK,
  REMOVE_BLOCK,
  DAY_MS,
  show,
  panel,
  typeTimeOff,
  ONLY_OWN,
} from "./settingsHarness.ts";
import { TimeOff } from "./TimeOff.tsx";
import { formatBlock } from "./timeOffForm.ts";

describe(TimeOff, () => {
  beforeEach(() => {
    pinClock();
  });

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("lists the artist's own, entered by hand, over the coming six weeks", async () => {
    expect.assertions(4);

    const seen = show("owner");
    const own = await panel("Leonor Vaz");
    const list = await within(own).findByRole("list", { name: m.agenda_time_off() });

    expect(within(list).getAllByRole("listitem")).toHaveLength(1);
    expect(within(list).getByText("Dentista")).toBeDefined();
    // Asked up to 15 February at 10:00, so the 14th is the last whole day.
    expect(within(own).getByText(m.agenda_time_off_until({ day: "14 de fevereiro de 2027" }))).toBeDefined();

    expect(rangeOf(seen.find(({ key }) => key === READ_AGENDA)?.query)).toBe(42 * DAY_MS);
  });

  it("adds one typed in the studio's zone, says when, and is blank again", async () => {
    expect.assertions(4);

    const added = {
      ...HOLIDAY,
      id: "new",
      startsAt: "2027-01-11T08:00:00Z",
      endsAt: "2027-01-11T09:00:00Z",
      note: "Médico",
    };
    const seen = show("owner", {
      ...ONLY_OWN,
      [READ_AGENDA]: onceThen(json(200, AGENDA), json(200, { ...AGENDA, busy: [added, HOLIDAY] })),
      [ADD_BLOCK]: json(201, added),
    });
    await screen.findByLabelText(m.agenda_time_off_start_day());
    typeTimeOff();
    fireEvent.change(screen.getByLabelText(m.agenda_time_off_note()), { target: { value: "Médico" } });
    press(m.agenda_time_off_add());

    const said = m.agenda_time_off_added({ when: formatBlock(added, AGENDA.timeZone) });

    await expect(screen.findByText(plain(said))).resolves.toBeDefined();
    expect(bodies(seen, ADD_BLOCK)).toStrictEqual([
      {
        artistId: OWN.userId,
        startsAt: "2027-01-11T08:00:00.000Z",
        endsAt: "2027-01-11T09:00:00.000Z",
        note: "Médico",
      },
    ]);
    expect(screen.getByLabelText(m.agenda_time_off_start_day())).toHaveProperty("value", "");
    await expect(screen.findByText("Médico")).resolves.toBeDefined();
  });

  it.each([
    ["invalid_time", m.agenda_time_off_end_day(), m.agenda_error_time_off()],
    ["invalid_note", m.agenda_time_off_note(), m.agenda_error_note()],
  ])("puts a refusal on its field and keeps what was typed (%s)", async (code, label, message) => {
    expect.hasAssertions();

    show("owner", { ...ONLY_OWN, [ADD_BLOCK]: json(422, { code, message: code }) });
    await screen.findByLabelText(m.agenda_time_off_start_day());
    typeTimeOff();
    press(m.agenda_time_off_add());

    await waitFor(() => {
      expect(errorOf(screen.getByLabelText(label))).toBe(message);
    });

    expect(screen.getByLabelText(m.agenda_time_off_start_time())).toHaveProperty("value", "09:00");
  });

  it("removes one, and gives focus to the section's title", async () => {
    expect.assertions(3);

    const seen = show("owner", {
      ...ONLY_OWN,
      [READ_AGENDA]: onceThen(json(200, AGENDA), json(200, { ...AGENDA, busy: [] })),
      [REMOVE_BLOCK]: empty(),
    });
    const name = m.agenda_time_off_remove_named({ when: when() });
    fireEvent.click(await screen.findByRole("button", { name }));

    await expect(screen.findByText(m.agenda_time_off_empty())).resolves.toBeDefined();
    expect(bodies(seen, REMOVE_BLOCK)).toHaveLength(1);
    expect(document.activeElement).toBe(screen.getByRole("heading", { name: m.agenda_time_off() }));
  });

  it.each([
    [404, "busy_block_not_found", m.agenda_time_off_not_found()],
    [409, "block_from_calendar", m.agenda_time_off_calendar()],
    [403, "owner_only", m.owner_only()],
    [500, "internal", m.agenda_time_off_remove_failed()],
  ])("says why one was not removed (%i %s)", async (status, code, message) => {
    expect.assertions(2);

    show("owner", { ...ONLY_OWN, [REMOVE_BLOCK]: json(status, { code, message: code }) });
    const name = m.agenda_time_off_remove_named({ when: when() });
    fireEvent.click(await screen.findByRole("button", { name }));
    const alert = await screen.findByRole("alert");

    expect(alert.textContent).toBe(message);
    expect(screen.getByRole("button", { name })).toBeDefined();
  });

  it("refuses last year's dates, on the end day, and saves nothing", async () => {
    expect.hasAssertions();

    const seen = show("owner", ONLY_OWN);
    await screen.findByLabelText(m.agenda_time_off_start_day());
    typeTimeOff();
    typeDate(m.agenda_time_off_start_day(), "2026-01-11");
    typeDate(m.agenda_time_off_end_day(), "2026-01-11");
    press(m.agenda_time_off_add());

    const endDay = screen.getByLabelText(m.agenda_time_off_end_day());

    await waitFor(() => {
      expect(errorOf(endDay)).toBe(m.agenda_error_time_off_past());
    });

    expect(bodies(seen, ADD_BLOCK)).toStrictEqual([]);
  });
});
