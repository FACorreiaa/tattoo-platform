import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Handler, Routes } from "@/testing/stubApi.ts";
import { pause } from "@/testing/stubApi.ts";

import type { SessionPatch } from "./agendaFixtures.ts";
import { agenda, session } from "./agendaFixtures.ts";
import { bodies, press } from "./agendaHarness.ts";
import { CONFIRM, openAgenda, READ_AGENDA, READ_SESSION, reading } from "./agendaPagesHarness.ts";
import { ASKED, askers, CONFIRMED, DECLINED, INES, RECORD, requesting } from "./requestsHarness.ts";
import { buttons, openSession, refusal } from "./sessionHarness.ts";
import { NOW, pinClock } from "./settingsHarness.ts";

const TITLE = "Pedidos por responder";
const CONFIRM_INES = "Confirmar o pedido de Inês Prado";
/** By this device's clock its time was up a minute ago. */
const OVER_HERE = { ...ASKED, expiresAt: "2027-01-04T08:59:00Z" } as const;
/** Its time is up in five seconds. */
const ENDING = { ...ASKED, expiresAt: "2027-01-04T09:00:05Z" } as const;
const TICK_MS = 15_000;
/** The agenda is asked for in the browser's zone, and again in the studio's, which the first answer tells. */
const ONE_READ = 2;

/** `before` until this device's clock reads that its time is up, and `after` from then on, as a right clock has it. */
function untilOver(before: Handler, after: Handler): Handler {
  return (request) => (Date.now() < Date.parse(ENDING.expiresAt) ? before(request) : after(request));
}

function confirmed(): Routes {
  const body = { appointment: session(CONFIRMED), client: { ...RECORD, created: true } };
  return { [CONFIRM]: () => Response.json(body) };
}

function answer(body: unknown): Handler {
  return () => Response.json(body);
}

/** The clock goes past the end, on a page that stays open. */
function letItEnd(): void {
  act(() => {
    vi.advanceTimersByTime(TICK_MS);
  });
}

function askFor(patch: SessionPatch): Handler {
  return answer(agenda({ requests: [session(patch)] }));
}

describe("the time to answer a request", () => {
  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  describe("on a device whose clock is ahead", () => {
    beforeEach(pinClock);

    it("does not end a request in the list, which is read again once and can be confirmed", async () => {
      expect.assertions(4);

      const { seen } = openAgenda("/app/agenda", {
        routes: { ...requesting([OVER_HERE], new Set()), ...confirmed() },
      });
      const section = await screen.findByRole("region", { name: TITLE });
      await waitFor(() => {
        expect(bodies(seen, READ_AGENDA)).toHaveLength(2 * ONE_READ);
      });
      // Longer than a loop would take to ask again.
      await pause(50);

      expect(bodies(seen, READ_AGENDA)).toHaveLength(2 * ONE_READ);
      expect(within(section).queryByText(/Tempo para responder/u)).toBeNull();

      press(CONFIRM_INES);

      await expect(screen.findByText(m.request_client_created())).resolves.toBeDefined();
    });

    it("does not end it on its page either", async () => {
      expect.assertions(5);

      const { seen } = await openSession({ ...reading(OVER_HERE), ...confirmed() });
      await waitFor(() => {
        expect(bodies(seen, READ_SESSION)).toHaveLength(2);
      });
      await pause(50);

      expect(bodies(seen, READ_SESSION)).toHaveLength(2);
      expect(screen.getByText(m.agenda_status_requested())).toBeDefined();
      expect(screen.queryByText(m.request_time_left())).toBeNull();

      press(m.request_confirm());

      await expect(screen.findByText(m.request_client_created())).resolves.toBeDefined();
    });

    it("leaves it to the API to say that it is over", async () => {
      expect.assertions(2);

      const over = { ...DECLINED, status: "expired" } as const;
      let current: SessionPatch = OVER_HERE;
      const refuse: Handler = (request) => {
        current = over;
        return refusal("invalid_transition")(request);
      };
      await openSession({ [READ_SESSION]: () => Response.json(session(current)), [CONFIRM]: refuse });
      press(m.request_confirm());

      await expect(screen.findByText(m.request_was_expired())).resolves.toBeDefined();
      expect(buttons()).toStrictEqual([]);
    });
  });

  describe("on a device whose clock is right", () => {
    beforeEach(() => {
      vi.useFakeTimers({ toFake: ["Date", "setInterval", "clearInterval"], now: NOW });
    });

    it("takes the row away once the API has it no more", async () => {
      expect.hasAssertions();

      const read = untilOver(askFor(ENDING), answer(agenda()));
      openAgenda("/app/agenda", { routes: { [READ_AGENDA]: read } });
      const section = await screen.findByRole("region", { name: TITLE });

      expect(askers(section)).toStrictEqual([INES]);

      letItEnd();

      await vi.waitFor(() => {
        expect(screen.queryByText(INES)).toBeNull();
      });
    });

    it("shows on its page that it expired", async () => {
      expect.assertions(2);

      const [open, expired] = [session(ENDING), session({ ...DECLINED, status: "expired" })];
      await openSession({ [READ_SESSION]: untilOver(answer(open), answer(expired)) });

      expect(buttons()).toContain(m.request_confirm());

      letItEnd();

      await expect(screen.findByText(m.request_end_expired())).resolves.toBeDefined();
    });
  });
});
