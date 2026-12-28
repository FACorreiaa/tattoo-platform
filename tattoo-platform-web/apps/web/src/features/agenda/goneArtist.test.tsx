import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { agenda, OTHER, OWN, session } from "./agendaFixtures.ts";
import { bodies, press } from "./agendaHarness.ts";
import { answering, MOVE, openAgenda, SESSION_PATH, TWO_ARTISTS } from "./agendaPagesHarness.ts";
import { changing, openSession, typeField } from "./sessionHarness.ts";
import { pinClock } from "./settingsHarness.ts";

// A session whose artist is no longer in the agenda: a guest whose visit is over, or was called off.

const GONE = "40000000-0000-4000-8000-000000000009";
const THEIRS = { artistId: GONE } as const;
const MOVED = { [MOVE]: { appointment: session(THEIRS), warnings: [] } };

function options(field: HTMLElement): (string | null)[] {
  return within(field)
    .getAllByRole("option")
    .map(({ textContent }) => textContent);
}

describe("a session whose artist has left", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it.each([
    ["one artist", { artists: [OWN] }],
    ["several", TWO_ARTISTS],
  ])("says so in the week of a studio with %s", async (_what, artists) => {
    expect.assertions(1);

    openAgenda("/app/agenda", { routes: answering({ ...artists, appointments: [session(THEIRS)] }) });
    const name = new RegExp(m.agenda_artist_gone(), "u");
    const row = await screen.findByRole("link", { name });

    expect(row.getAttribute("href")).toBe(SESSION_PATH);
  });

  it("says so on its page, and keeps it theirs when only the time changes", async () => {
    expect.hasAssertions();

    const { seen } = await openSession({ ...changing(THEIRS, THEIRS, MOVED), ...answering(TWO_ARTISTS) });

    expect(screen.getByText(m.agenda_artist_gone())).toBeDefined();

    press(m.session_move());
    const artist = screen.getByLabelText(m.agenda_artist());

    expect(artist).toHaveProperty("value", GONE);

    typeField(m.session_time(), "12:00");
    press(m.agenda_artist_save());
    await waitFor(() => {
      expect(bodies(seen, MOVE)).toHaveLength(1);
    });

    expect(bodies(seen, MOVE)[0]).not.toHaveProperty("artistId");
  });

  it.each([
    ["the studio's one artist", agenda({ artists: [OWN] }), OWN],
    ["the first of several", agenda(TWO_ARTISTS), OWN],
    ["another of several", agenda(TWO_ARTISTS), OTHER],
  ])("can be given to %s", async (_who, answer, { userId }) => {
    expect.hasAssertions();

    const { seen } = await openSession({ ...changing(THEIRS, {}, MOVED), ...answering(answer) });
    press(m.session_move());
    typeField(m.agenda_artist(), userId);

    const artist = screen.getByLabelText(m.agenda_artist());

    expect(options(artist)).toContain(m.agenda_artist_gone());

    press(m.agenda_artist_save());
    await waitFor(() => {
      expect(bodies(seen, MOVE)).toMatchObject([{ artistId: userId }]);
    });
  });
});
