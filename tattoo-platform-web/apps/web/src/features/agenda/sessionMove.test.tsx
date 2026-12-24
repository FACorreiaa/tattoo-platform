import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { OTHER, OWN, session } from "./agendaFixtures.ts";
import { bodies, errorOf, press } from "./agendaHarness.ts";
import { answering, CANCEL, MOVE, reading, TWO_ARTISTS, UPDATE } from "./agendaPagesHarness.ts";
import { buttons, changing, openSession, refusal, typeField } from "./sessionHarness.ts";
import { pinClock } from "./settingsHarness.ts";

const LATER = { startsAt: "2027-01-05T10:00:00Z", endsAt: "2027-01-05T11:00:00Z", conflict: true };
const CANCELLED = { status: "cancelled" } as const;

describe("moving and cancelling a session", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("moves in place, from the time it has, and shows the warnings about the new one", async () => {
    expect.assertions(5);

    const answer = { appointment: session(LATER), warnings: ["over_busy"] };
    const { seen } = await openSession(changing({}, LATER, { [MOVE]: answer }));
    press(m.session_move());
    const time = screen.getByLabelText(m.session_time());

    expect(time).toHaveProperty("value", "11:00");
    expect(screen.getByRole("heading", { name: m.session_move() })).toBe(document.activeElement);

    typeField(m.session_day(), "2027-01-05");
    press(m.agenda_artist_save());

    await expect(screen.findByText(m.session_warning_busy())).resolves.toBeDefined();
    expect(screen.getByText(/terça-feira, 5 de janeiro/u)).toBeDefined();
    expect(bodies(seen, MOVE)).toStrictEqual([
      { startsAt: "2027-01-05T10:00:00.000Z", durationMinutes: 60, notifyClient: true },
    ]);
  });

  it("can change the artist when there are several", async () => {
    expect.hasAssertions();

    const routes = changing({}, {}, { [MOVE]: { appointment: session(), warnings: [] } });
    const { seen } = await openSession({ ...routes, ...answering(TWO_ARTISTS) });
    press(m.session_move());

    expect(screen.getByLabelText(m.agenda_artist())).toHaveProperty("value", OWN.userId);

    typeField(m.agenda_artist(), OTHER.userId);
    press(m.agenda_artist_save());
    await waitFor(() => {
      expect(bodies(seen, MOVE)).toMatchObject([{ artistId: OTHER.userId }]);
    });
  });

  it.each([
    ["the hour", [m.session_time, "12:00"], { startsAt: "2027-01-05T11:00:00.000Z" }],
    ["the artist", [m.agenda_artist, OWN.userId], { startsAt: "2027-01-05T10:00:00.000Z", artistId: OWN.userId }],
  ] as const)(
    "changes only %s of a session that another tab moved while the form was open",
    async (_what, [label, value], sent) => {
      expect.hasAssertions();

      const elsewhere = { ...LATER, endsAt: "2027-01-05T12:00:00Z", artistId: OTHER.userId, depositPaid: true };
      const answers = { [UPDATE]: session(elsewhere), [MOVE]: { appointment: session(elsewhere), warnings: [] } };
      const { seen } = await openSession({ ...changing({}, elsewhere, answers), ...answering(TWO_ARTISTS) });
      press(m.session_move());
      fireEvent.click(screen.getByRole("checkbox", { name: m.session_deposit_paid() }));
      await screen.findByText(/terça-feira, 5 de janeiro/u);

      // What nobody touched is shown as it is sent.
      expect(screen.getByLabelText(m.agenda_artist())).toHaveProperty("value", OTHER.userId);

      typeField(label(), value);
      press(m.agenda_artist_save());

      await waitFor(() => {
        expect(bodies(seen, MOVE)).toStrictEqual([{ ...sent, durationMinutes: 120, notifyClient: true }]);
      });
    },
  );

  it("keeps the hour it has when only its length changes, the second time the clocks read it", async () => {
    expect.hasAssertions();

    // 02:30 in Madrid, an hour after the first 02:30 of the night the clocks go back.
    const twice = { startsAt: "2027-10-31T01:30:00Z", endsAt: "2027-10-31T02:30:00Z" };
    const { seen } = await openSession(
      changing(twice, twice, { [MOVE]: { appointment: session(twice), warnings: [] } }),
    );
    press(m.session_move());

    expect(screen.getByLabelText(m.session_time())).toHaveProperty("value", "02:30");

    typeField(m.services_duration_label(), "90");
    press(m.agenda_artist_save());

    await waitFor(() => {
      expect(bodies(seen, MOVE)).toMatchObject([{ startsAt: "2027-10-31T01:30:00.000Z", durationMinutes: 90 }]);
    });
  });

  it("says on the hour that it is taken, and goes back to where it was", async () => {
    expect.hasAssertions();

    await openSession({ ...reading(), [MOVE]: refusal("slot_taken") });
    press(m.session_move());
    typeField(m.session_time(), "12:00");
    press(m.agenda_artist_save());
    const time = screen.getByLabelText(m.session_time());
    await waitFor(() => {
      expect(errorOf(time)).toBe(m.session_slot_taken());
    });

    press(m.session_cancel_back());

    expect(screen.queryByLabelText(m.session_time())).toBeNull();
    expect(screen.getByRole("button", { name: m.session_move() })).toBe(document.activeElement);
  });

  it("asks before it cancels, stays, and then offers nothing", async () => {
    expect.assertions(5);

    const { pathname, seen } = await openSession(changing({}, CANCELLED, { [CANCEL]: session(CANCELLED) }));
    press(m.session_cancel());
    const dialog = await screen.findByRole("dialog", { name: m.session_cancel_title() });

    expect(dialog.textContent).toContain("Rita Visitante");
    expect(bodies(seen, CANCEL)).toHaveLength(0);

    fireEvent.click(within(dialog).getByRole("button", { name: m.session_cancel() }));
    await screen.findByText(m.session_cancelled());

    expect(screen.getByText(m.agenda_status_cancelled())).toBeDefined();
    expect(pathname()).toBe(`/app/agenda/${session().id}`);
    expect([...buttons(), ...screen.queryAllByRole("link", { name: /WhatsApp/u })]).toStrictEqual([]);
  });
});
