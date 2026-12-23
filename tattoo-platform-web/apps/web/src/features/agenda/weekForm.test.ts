import { describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import type { RangeDraft, WeekDraft } from "./weekForm.ts";
import { checkWeek, nextRange, weekdayName, weekOf } from "./weekForm.ts";

/** A week with these ranges on Monday, keyed by their place. */
function monday(...ranges: [start: string, end: string][]): WeekDraft {
  const day: RangeDraft[] = ranges.map(([start, end], index) => ({ key: String(index), start, end }));
  return [day, [], [], [], [], [], []];
}

describe(weekOf, () => {
  it("puts each rule on its day, Monday first, and the end of the day at 00:00", () => {
    const week = weekOf([
      { weekday: 1, startMin: 0, endMin: 545 },
      { weekday: 7, startMin: 1080, endMin: 1440 },
    ]);

    expect(week.map((day) => day.map(({ start, end }) => `${start}-${end}`))).toStrictEqual([
      ["00:00-09:05"],
      [],
      [],
      [],
      [],
      [],
      ["18:00-00:00"],
    ]);
  });
});

describe(weekdayName, () => {
  it("names the days from Monday, with a capital", () => {
    expect([weekdayName(0), weekdayName(6)]).toStrictEqual(["Segunda-feira", "Domingo"]);
  });
});

describe(nextRange, () => {
  it("opens a closed day with usual hours, and adds blank ones after that", () => {
    const first = nextRange([]);
    const second = nextRange([first]);

    expect(first).toMatchObject({ start: "10:00", end: "19:00" });
    expect(second).toMatchObject({ start: "", end: "" });
    expect(second.key).not.toBe(first.key);
  });
});

describe(checkWeek, () => {
  it("sends the ranges of a day in order, ones that touch included, and 00:00 as the end of the day", () => {
    expect(checkWeek(monday(["14:00", "00:00"], ["10:00", "14:00"]))).toStrictEqual({
      errors: {},
      rules: [
        { weekday: 1, startMin: 600, endMin: 840 },
        { weekday: 1, startMin: 840, endMin: 1440 },
      ],
    });
  });

  it("takes a whole day, from 00:00 to 00:00", () => {
    expect(checkWeek(monday(["00:00", "00:00"])).rules).toStrictEqual([{ weekday: 1, startMin: 0, endMin: 1440 }]);
  });

  it("says what is wrong on each range at fault, and on no other", () => {
    const { errors } = checkWeek(
      monday(["10:00", ""], ["12:00", "11:00"], ["15:00", "15:00"], ["16:00", "18:00"], ["17:59", "20:00"]),
    );

    expect(errors).toStrictEqual({
      0: m.agenda_error_range_blank(),
      1: m.agenda_error_range_order(),
      2: m.agenda_error_range_order(),
      4: m.agenda_error_range_overlap(),
    });
  });

  it("sees an overlap with a range that is not the one just before", () => {
    const { errors } = checkWeek(monday(["09:00", "18:00"], ["10:00", "11:00"], ["12:00", "13:00"]));

    expect(Object.keys(errors)).toStrictEqual(["1", "2"]);
  });
});
