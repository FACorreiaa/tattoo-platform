import { cleanup, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { json } from "@/testing/stubApi.ts";

import { OTHER, OWN } from "./agendaFixtures.ts";
import { bodies, press } from "./agendaHarness.ts";
import { ARTISTS, openSettings, panel, pinClock, SAVE_OTHER } from "./settingsHarness.ts";

// The hours of a guest artist, whom the owner opens from the guest spots.

const GUEST = { ...OTHER, guestName: "Rita Ink" };
const WITH_GUEST = { [ARTISTS]: json(200, { items: [OWN, GUEST] }), [SAVE_OTHER]: json(200, GUEST) };

describe("a guest's hours", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("open from their address, under the name in the invitation, which is their public name until another is saved", async () => {
    expect.assertions(3);

    const { seen } = openSettings("owner", WITH_GUEST, `?artist=${GUEST.userId}`);
    const theirs = await panel("Rita Ink");

    expect(within(theirs).getByText(GUEST.email)).toBeDefined();
    expect(within(theirs).getByLabelText(m.agenda_name_label())).toHaveProperty("value", "Rita Ink");

    press(m.agenda_artist_save());
    await screen.findByText(m.agenda_artist_saved());

    expect(bodies(seen, SAVE_OTHER)).toMatchObject([{ displayName: "Rita Ink" }]);
  });

  it("are the user's own when the address names nobody who has an agenda", async () => {
    expect.assertions(1);

    openSettings("owner", WITH_GUEST, "?artist=40000000-0000-4000-8000-000000000009");

    await expect(panel("Leonor Vaz")).resolves.toBeDefined();
  });
});
