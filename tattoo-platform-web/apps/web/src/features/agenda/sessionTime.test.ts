import { parseDate } from "@internationalized/date";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { setLocale } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";

import { plain } from "./agendaHarness.ts";
import { jumpNote } from "./sessionTime.ts";

const TYPED = { artist: "", day: parseDate("2027-03-28"), duration: "60" };

describe(jumpNote, () => {
  beforeEach(() => {
    setLocale("en");
  });

  afterEach(() => {
    setLocale("pt-PT");
  });

  it("compares with the hour as the native input writes it, and says the new one as the page does", () => {
    expect.assertions(2);

    expect(jumpNote({ ...TYPED, time: "09:00" }, "Europe/Madrid")).toBeUndefined();
    expect(plain(jumpNote({ ...TYPED, time: "02:30" }, "Europe/Madrid"))).toBe(
      m.session_time_jump({ time: "3:00 AM" }),
    );
  });
});
