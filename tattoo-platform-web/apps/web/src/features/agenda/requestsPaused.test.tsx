import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { openAgenda } from "./agendaPagesHarness.ts";
import { requesting, requestList } from "./requestsHarness.ts";
import { pinClock } from "./settingsHarness.ts";

describe("the section of requests when there are none", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it.each([
    ["is not there while the studio takes them", {}, undefined],
    [
      "says that others have to be answered first, though none is this artist's",
      { bookingPauseReason: "open_requests" },
      "A marcação online está em pausa: há 20 pedidos por responder. Responde a alguns para voltares a receber novos.",
    ],
    [
      "says that too many came in a day, and that it ends by itself",
      { bookingPauseReason: "daily_requests" },
      "A marcação online está em pausa: chegaram 40 pedidos nas últimas 24 horas. Volta a abrir sozinha.",
    ],
  ] as const)("%s", async (_what, patch, words) => {
    expect.assertions(2);

    openAgenda("/app/agenda", { routes: requesting([], new Set(), patch) });
    await screen.findByText(m.agenda_week_empty());

    expect(screen.queryByText(/em pausa/u)?.textContent).toBe(words);
    expect(requestList("Pedidos por responder") === null).toBe(words === undefined);
  });
});
