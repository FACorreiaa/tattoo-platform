import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { json } from "@/testing/stubApi.ts";

import { OTHER, OWN } from "./agendaFixtures.ts";
import { bodies, errorOf, press } from "./agendaHarness.ts";
import {
  SAVE_OWN,
  SAVE_OTHER,
  TUESDAY,
  MONDAY,
  show,
  panel,
  choose,
  setTime,
  typeIn,
  times,
  ONLY_OWN,
} from "./settingsHarness.ts";
import { WeekFields } from "./WeekFields.tsx";

describe(WeekFields, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("adds and removes ranges, moving focus with them, and sends the whole week", async () => {
    expect.assertions(5);

    const seen = show("owner", { ...ONLY_OWN, [SAVE_OWN]: json(200, OWN) });
    const own = await panel("Leonor Vaz");

    press(m.agenda_range_add_named({ day: MONDAY }));

    expect(document.activeElement).toBe(times(own, MONDAY)[0]);

    press(m.agenda_range_remove_named({ number: 1, day: TUESDAY }));

    expect(times(own, TUESDAY).map(({ value }) => value)).toStrictEqual(["14:00", "19:00"]);
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: m.agenda_range_add_named({ day: TUESDAY }) }),
    );

    typeIn(own, m.agenda_name_label(), " Leonor ");
    press(m.agenda_artist_save());

    await expect(screen.findByText(m.agenda_artist_saved())).resolves.toBeDefined();
    expect(bodies(seen, SAVE_OWN)).toStrictEqual([
      {
        displayName: "Leonor",
        bookableOnline: true,
        rules: [
          { weekday: 1, startMin: 600, endMin: 1140 },
          { weekday: 2, startMin: 840, endMin: 1140 },
          { weekday: 6, startMin: 1080, endMin: 1440 },
        ],
      },
    ]);
  });

  it("takes at most four ranges a day", async () => {
    expect.assertions(2);

    show("owner", ONLY_OWN);
    const own = await panel("Leonor Vaz");
    press(m.agenda_range_add_named({ day: TUESDAY }));
    press(m.agenda_range_add_named({ day: TUESDAY }));

    expect(times(own, TUESDAY)).toHaveLength(8);
    expect(screen.queryByRole("button", { name: m.agenda_range_add_named({ day: TUESDAY }) })).toBeNull();
  });

  it("says what is wrong on both fields of a range, and asks nothing of the API", async () => {
    expect.hasAssertions();

    const seen = show("owner", ONLY_OWN);
    const own = await panel("Leonor Vaz");
    const [start, end] = times(own, TUESDAY).slice(2);
    setTime(start, "12:00");
    press(m.agenda_artist_save());

    await waitFor(() => {
      expect(errorOf(start)).toBe(m.agenda_error_range_overlap());
    });

    expect(errorOf(end)).toBe(m.agenda_error_range_overlap());
    expect(document.activeElement).toBe(start);
    expect(bodies(seen, SAVE_OWN)).toStrictEqual([]);
  });

  it("keeps what is typed for one artist while another is shown and saved", async () => {
    expect.assertions(2);

    const named = { ...OTHER, displayName: "Rui" };
    show("owner", { [SAVE_OTHER]: json(200, named) });
    typeIn(await panel("Leonor Vaz"), m.agenda_name_label(), "Por guardar");
    await choose(OTHER.userId);
    typeIn(await panel(OTHER.email), m.agenda_name_label(), "Rui");
    press(m.agenda_artist_save());

    await expect(panel("Rui")).resolves.toBeDefined();

    await choose(OWN.userId);
    const own = await panel("Leonor Vaz");

    expect(within(own).getByLabelText(m.agenda_name_label())).toHaveProperty("value", "Por guardar");
  });

  it("puts a refused name on its field, and keeps what was typed", async () => {
    expect.hasAssertions();

    show("owner", { ...ONLY_OWN, [SAVE_OWN]: json(422, { code: "invalid_display_name", message: "x" }) });
    const own = await panel("Leonor Vaz");
    typeIn(own, m.agenda_name_label(), "Leo");
    press(m.agenda_artist_save());

    const field = within(own).getByLabelText(m.agenda_name_label());

    await waitFor(() => {
      expect(errorOf(field)).toBe(m.agenda_error_name());
    });

    expect(field).toHaveProperty("value", "Leo");
  });

  it.each([
    [422, "invalid_rules", m.agenda_error_week()],
    [404, "artist_not_found", m.agenda_artist_not_found()],
    [403, "owner_only", m.owner_only()],
    [403, "forbidden_for_guest", m.forbidden_for_guest()],
    [500, "internal", m.agenda_save_failed()],
  ])("says why the week was refused, once, and keeps it (%i %s)", async (status, code, message) => {
    expect.assertions(2);

    show("owner", { ...ONLY_OWN, [SAVE_OWN]: json(status, { code, message: code }) });
    const own = await panel("Leonor Vaz");
    press(m.agenda_range_add_named({ day: MONDAY }));
    press(m.agenda_artist_save());
    const alerts = await screen.findAllByRole("alert");

    expect(alerts.map(({ textContent }) => textContent)).toStrictEqual([message]);
    expect(times(own, MONDAY)).toHaveLength(2);
  });
});
