import { parseDate } from "@internationalized/date";
import { describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { HOLIDAY } from "./agendaFixtures.ts";
import type { TimeOffDraft } from "./timeOffForm.ts";
import { checkTimeOff, formatBlock, NO_TIME_OFF } from "./timeOffForm.ts";

const WHERE = { artistId: "a1", timeZone: "Europe/Madrid" };

function draft(start: string, end: string, note = ""): TimeOffDraft {
  const [startDay = "", startTime = ""] = start.split(" ");
  const [endDay = "", endTime = ""] = end.split(" ");
  return { startDay: parseDate(startDay), startTime, endDay: parseDate(endDay), endTime, note };
}

describe(checkTimeOff, () => {
  it("sends the studio's times as instants, across a change of the clocks", () => {
    expect(checkTimeOff(draft("2027-03-27 00:00", "2027-03-29 00:00", " Férias "), WHERE)).toStrictEqual({
      errors: {},
      input: {
        artistId: "a1",
        startsAt: "2027-03-26T23:00:00.000Z",
        endsAt: "2027-03-28T22:00:00.000Z",
        note: "Férias",
      },
    });
  });

  it("leaves a blank note out", () => {
    expect(checkTimeOff(draft("2027-01-11 10:00", "2027-01-11 11:00", "  "), WHERE).input).not.toHaveProperty("note");
  });

  it("asks for each part that is missing", () => {
    expect(checkTimeOff(NO_TIME_OFF, WHERE)).toStrictEqual({
      errors: {
        startDay: m.agenda_error_day(),
        startTime: m.agenda_error_time(),
        endDay: m.agenda_error_day(),
        endTime: m.agenda_error_time(),
      },
    });
  });

  it.each([
    ["the hour, on one day", "2027-01-11 10:00", { endTime: m.agenda_error_time_off_order() }],
    ["the day, over two", "2027-01-10 12:00", { endDay: m.agenda_error_time_off_order() }],
    ["the day, when too long", "2028-01-12 10:01", { endDay: m.agenda_error_time_off() }],
  ])("puts what is wrong with the end on %s", (_where, end, errors) => {
    expect(checkTimeOff(draft("2027-01-11 10:00", end), WHERE)).toStrictEqual({ errors });
  });

  it("takes exactly 366 days", () => {
    expect(checkTimeOff(draft("2027-01-11 10:00", "2028-01-12 10:00"), WHERE).errors).toStrictEqual({});
  });

  it.each([
    ["🖤", 500, {}],
    ["x", 501, { note: m.agenda_error_note() }],
  ])("counts a note's characters as the API does (%s, %i)", (character, count, errors) => {
    const typed = draft("2027-01-11 10:00", "2027-01-11 11:00", character.repeat(count));

    expect(checkTimeOff(typed, WHERE).errors).toStrictEqual(errors);
  });
});

describe(formatBlock, () => {
  it("says the day once, in the studio's zone", () => {
    const text = formatBlock(HOLIDAY, "Europe/Madrid");

    expect(text.match(/11/gu)).toHaveLength(2);
    expect(text).toContain("11:00");
    expect(text).toContain("13:30");
  });
});
