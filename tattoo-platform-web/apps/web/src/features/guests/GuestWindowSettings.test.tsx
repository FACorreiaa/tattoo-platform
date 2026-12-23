import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { todayQuery, weekQuery } from "@/features/agenda/agendaDays.ts";
import { AGENDA } from "@/features/agenda/agendaFixtures.ts";
import { m } from "@/paraglide/messages.js";
import type { RenderedRoutes } from "@/testing/renderRoutes.tsx";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Handler } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { GuestWindowSettings } from "./GuestWindowSettings.tsx";

const SETTINGS = { guestAccessDaysBefore: 14, guestAccessDaysAfter: 7, timeZone: "Europe/Lisbon" };

function Page(): ReactElement {
  return <GuestWindowSettings studioSlug="demo" />;
}

function open(save: Handler = json(200, SETTINGS)): RenderedRoutes & { seen: ReturnType<typeof stubApi> } {
  const seen = stubApi({ "GET /studio/settings": json(200, SETTINGS), "PATCH /studio/settings": save });
  return { ...renderRoutes({ "/app/guests": Page }, "/app/guests"), seen };
}

function show(save?: Handler): ReturnType<typeof stubApi> {
  return open(save).seen;
}

describe(GuestWindowSettings, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("shows the studio's window and time zone", async () => {
    expect.assertions(3);

    show();

    await expect(screen.findByDisplayValue("14")).resolves.toBeDefined();
    expect(screen.getByLabelText(m.window_after_label())).toHaveProperty("value", "7");
    expect(screen.getByLabelText(m.window_time_zone_label())).toHaveProperty("value", "Europe/Lisbon");
  });

  it("lists exactly the five studio time zones, labelled in the active language", async () => {
    expect.assertions(2);

    show();
    const zone = await screen.findByLabelText(m.window_time_zone_label());
    const options = within(zone).getAllByRole("option");

    expect(options.map((option) => option.getAttribute("value"))).toStrictEqual([
      "Europe/Lisbon",
      "Europe/Madrid",
      "Europe/London",
      "Atlantic/Azores",
      "Atlantic/Madeira",
    ]);
    expect(options.map((option) => option.textContent)).toStrictEqual([
      m.tz_europe_lisbon(),
      m.tz_europe_madrid(),
      m.tz_europe_london(),
      m.tz_atlantic_azores(),
      m.tz_atlantic_madeira(),
    ]);
  });

  it("saves all three settings and says so", async () => {
    expect.assertions(2);

    const seen = show(json(200, { guestAccessDaysBefore: 10, guestAccessDaysAfter: 3, timeZone: "Atlantic/Azores" }));
    fireEvent.change(await screen.findByLabelText(m.window_before_label()), { target: { value: "10" } });
    fireEvent.change(screen.getByLabelText(m.window_after_label()), { target: { value: "3" } });
    fireEvent.change(screen.getByLabelText(m.window_time_zone_label()), { target: { value: "Atlantic/Azores" } });
    fireEvent.click(screen.getByRole("button", { name: m.window_save() }));

    await expect(screen.findByText(m.window_saved())).resolves.toBeDefined();
    expect(seen.find(({ key }) => key === "PATCH /studio/settings")?.body).toStrictEqual({
      guestAccessDaysBefore: 10,
      guestAccessDaysAfter: 3,
      timeZone: "Atlantic/Azores",
    });
  });

  it("has the studio's agenda read again, for its days are those of the time zone, and no other studio's", async () => {
    expect.assertions(2);

    const { queryClient } = open(json(200, { ...SETTINGS, timeZone: "Atlantic/Azores" }));
    const days = { ...AGENDA, today: "2027-01-04", days: [] };
    const mine = [weekQuery("demo", undefined, undefined).queryKey, todayQuery("demo").queryKey];
    const other = todayQuery("other").queryKey;
    for (const key of [...mine, other]) {
      queryClient.setQueryData(key, days);
    }
    fireEvent.change(await screen.findByLabelText(m.window_time_zone_label()), {
      target: { value: "Atlantic/Azores" },
    });
    fireEvent.click(screen.getByRole("button", { name: m.window_save() }));
    await screen.findByText(m.window_saved());

    expect(mine.map((key) => queryClient.getQueryState(key)?.isInvalidated)).toStrictEqual([true, true]);
    expect(queryClient.getQueryState(other)?.isInvalidated).toBe(false);
  });

  it("says why the time zone cannot change now, and keeps what was chosen", async () => {
    expect.assertions(2);

    show(json(422, { code: "time_zone_in_use", message: "x" }));
    const zone = await screen.findByLabelText(m.window_time_zone_label());
    fireEvent.change(zone, { target: { value: "Atlantic/Azores" } });
    fireEvent.click(screen.getByRole("button", { name: m.window_save() }));

    await expect(screen.findByText(m.window_error_time_zone_in_use())).resolves.toBeDefined();
    expect(zone).toHaveProperty("value", "Atlantic/Azores");
  });

  it("keeps days between 0 and 60, without asking the API", async () => {
    expect.assertions(2);

    const seen = show();
    fireEvent.change(await screen.findByLabelText(m.window_before_label()), { target: { value: "61" } });
    fireEvent.click(screen.getByRole("button", { name: m.window_save() }));

    await expect(screen.findByText(m.window_days_invalid())).resolves.toBeDefined();
    expect(seen.map(({ key }) => key)).not.toContain("PATCH /studio/settings");
  });

  it("says so when saving fails", async () => {
    expect.assertions(1);

    show(json(500, { code: "internal", message: "x" }));
    fireEvent.click(await screen.findByRole("button", { name: m.window_save() }));

    await expect(screen.findByText(m.window_failed())).resolves.toBeDefined();
  });
});
