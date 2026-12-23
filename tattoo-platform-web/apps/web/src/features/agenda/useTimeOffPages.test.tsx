import type { QueryClient } from "@tanstack/react-query";
import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Handler } from "@/testing/stubApi.ts";

import { HOLIDAY } from "./agendaFixtures.ts";
import { press } from "./agendaHarness.ts";
import { agendaKey } from "./agendaQueries.ts";
import { agendaWith, NOW, ONLY_OWN, openSettings, pinClock, READ_AGENDA } from "./settingsHarness.ts";
import { useTimeOffPages } from "./useTimeOffPages.ts";

/** Far more tries than one press may take, and yet an end to them. */
const ENDLESS = 30;
const EASTER = {
  ...HOLIDAY,
  id: "50000000-0000-4000-8000-000000000004",
  startsAt: "2027-03-25T09:00:00Z",
  endsAt: "2027-03-27T09:00:00Z",
  note: "Páscoa",
};

interface Restless {
  handler: Handler;
  /** The client whose agenda changes. */
  changes: (client: QueryClient) => void;
  calm: () => void;
  /** How often the next window was asked for. */
  asked: () => number;
}

/** `GET /agenda` when someone changes the agenda each time the next window is asked for, which cuts that read short. */
function restless(answer: Handler): Restless {
  const clients: QueryClient[] = [];
  let left = ENDLESS;
  let asked = 0;
  return {
    handler: (request) => {
      if (new URL(request.url).searchParams.get("from") !== NOW.toISOString()) {
        asked += 1;
        for (const client of asked <= left ? clients : []) {
          void client.invalidateQueries({ queryKey: agendaKey("demo") });
        }
      }
      return answer(request);
    },
    changes: (client) => {
      clients.push(client);
    },
    calm: () => {
      left = 0;
    },
    asked: () => asked,
  };
}

describe(useTimeOffPages, () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("stops asking for more when the agenda keeps changing, says so, and tries again on the next press", async () => {
    expect.assertions(5);

    const { handler, changes, calm, asked } = restless(agendaWith([HOLIDAY, EASTER]));
    changes(openSettings("owner", { ...ONLY_OWN, [READ_AGENDA]: handler }).queryClient);
    fireEvent.click(await screen.findByRole("button", { name: m.agenda_time_off_more() }));
    const alert = await screen.findByRole("alert");

    expect(alert.textContent).toBe(m.agenda_time_off_more_failed());
    expect(screen.getByText("Dentista")).toBeDefined();
    expect(asked()).toBe(5);

    calm();
    press(m.common_retry());

    await expect(screen.findByText("Páscoa")).resolves.toBeDefined();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});
