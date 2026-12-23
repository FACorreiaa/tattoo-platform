import { afterEach, describe, expect, it } from "vite-plus/test";

import { plain } from "@/features/agenda/agendaHarness.ts";
import { setLocale } from "@/features/i18n/locale.ts";

import { clockTime } from "./studioText.ts";

describe(clockTime, () => {
  afterEach(() => {
    setLocale("pt-PT");
  });

  it.each([
    ["pt-PT", "09:00", "15:00"],
    ["en", "9:00 AM", "3:00 PM"],
    ["es", "09:00", "15:00"],
  ] as const)("writes the hour as %s does", (locale, morning, afternoon) => {
    expect.assertions(2);

    setLocale(locale);

    expect(plain(clockTime("2027-01-04T09:00:00Z", "Europe/Lisbon"))).toBe(morning);
    expect(plain(clockTime("2027-01-04T15:00:00Z", "Europe/Lisbon"))).toBe(afternoon);
  });
});
