import { describe, expect, it } from "vite-plus/test";

import { formatDuration } from "@/lib/studioText.ts";
import { m } from "@/paraglide/messages.js";

import { FLASH, LONG } from "./agendaFixtures.ts";
import type { ServiceDraft } from "./serviceForm.ts";
import { checkService, draftOfService, durationOptions } from "./serviceForm.ts";

function draft(patch: Partial<ServiceDraft> = {}): ServiceDraft {
  return { ...draftOfService(FLASH), ...patch };
}

const PRICE_ERROR = m.rules_error_minimum({ max: "10 000 €" }).slice(0, 20);

describe(draftOfService, () => {
  it("shows a service as it would be typed, with no deposit left blank", () => {
    expect(draftOfService(FLASH)).toMatchObject({ price: "80", deposit: "20,50", duration: "60" });
    expect(draftOfService(LONG)).toMatchObject({ price: "450", deposit: "", priceFrom: true });
  });
});

describe(checkService, () => {
  it("sends every field, trimmed, and a blank deposit as none", () => {
    expect(checkService(draft({ name: "  Fine line ", description: " x ", deposit: " " }))).toStrictEqual({
      errors: {},
      input: {
        name: "Fine line",
        description: "x",
        priceCents: 8000,
        priceFrom: false,
        durationMinutes: 60,
        depositCents: 0,
        bookableOnline: true,
      },
    });
  });

  it.each([
    [{ name: " " }, { name: m.services_error_name() }],
    [{ name: "x".repeat(81) }, { name: m.services_error_name() }],
    [{ description: "x".repeat(501) }, { description: m.services_error_description() }],
    [{ deposit: "80,01" }, { deposit: m.services_error_deposit() }],
    [{ deposit: "vinte" }, { deposit: m.services_error_deposit() }],
  ])("refuses %j", (patch, errors) => {
    expect(checkService(draft(patch))).toStrictEqual({ errors });
  });

  it.each(["", "oitenta", "10000,01"])("asks only for the price when it is %j", (price) => {
    const { errors, input } = checkService(draft({ price }));

    expect(Object.keys(errors)).toStrictEqual(["price"]);
    expect(errors.price).toContain(PRICE_ERROR);
    expect(input).toBeUndefined();
  });

  it("takes the API's limits themselves", () => {
    const most = { name: "🖤".repeat(80), description: "x".repeat(500), price: "10000", deposit: "10000" };

    expect(checkService(draft(most)).input).toMatchObject({ priceCents: 1_000_000, depositCents: 1_000_000 });
  });
});

describe(formatDuration, () => {
  it("says hours and minutes, and neither when it is none", () => {
    expect([45, 120, 150].map((minutes) => formatDuration(minutes))).toStrictEqual(["45 min", "2 h", "2 h 30 min"]);
  });
});

describe(durationOptions, () => {
  it("goes from a quarter of an hour to twelve, by the quarter", () => {
    const values = durationOptions().map(({ value }) => Number(value));

    expect([values.length, values[0], values[1], values.at(-1)]).toStrictEqual([48, 15, 30, 720]);
  });
});
