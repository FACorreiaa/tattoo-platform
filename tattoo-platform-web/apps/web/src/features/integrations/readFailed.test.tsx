import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { bodies, press } from "@/features/agenda/agendaHarness.ts";
import { pinClock } from "@/features/agenda/settingsHarness.ts";
import { m } from "@/paraglide/messages.js";
import type { Handler } from "@/testing/stubApi.ts";
import { gated, json, onceThen } from "@/testing/stubApi.ts";

import {
  AFTER_RETRY,
  box,
  card,
  CONNECTED,
  failingFirst,
  heading,
  MAIN,
  NOT_CONNECTED,
  openCard,
  READ_CALENDAR,
  READ_LIST,
  refusal,
} from "./calendarHarness.ts";
import { ReadFailed } from "./ReadFailed.tsx";

const HOUR_MS = 3_600_000;
const FAILS = json(500, {});
/** Came for the card: only then is a read that failed said. */
const CAME = "#agenda-calendar";

/** "Tentar outra vez" of the card, with the focus, as a press leaves it. */
function pressRetry(): HTMLElement {
  const button = screen.getByRole("button", { name: m.common_retry() });
  button.focus();
  press(m.common_retry());
  return button;
}

/** The connection, read after the list was refused: the clock is pinned, so it has to be moved. */
const readLater: Handler = (request) => {
  vi.setSystemTime(Date.now() + 1);
  return json(200, CONNECTED)(request);
};

describe(ReadFailed, () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  describe("the connection", () => {
    it.each([CAME, "?calendar=connected"])("is said to someone who came for it: %s", async (search) => {
      expect.assertions(2);

      openCard(CONNECTED, { search, routes: { [READ_CALENDAR]: FAILS } });

      await expect(screen.findByText(m.calendar_failed(), {}, AFTER_RETRY)).resolves.toBeDefined();
      expect(document.activeElement).toBe(heading());
    });

    it("is not said to someone who did not: the studio may have no calendar at all", async () => {
      expect.hasAssertions();

      const { queryClient, seen } = openCard(CONNECTED, { routes: { [READ_CALENDAR]: FAILS } });
      await screen.findByText(m.agenda_time_off_add_title());
      await waitFor(() => {
        expect(bodies(seen, READ_CALENDAR)).toHaveLength(2);
      }, AFTER_RETRY);
      await waitFor(() => {
        expect(queryClient.isFetching()).toBe(0);
      });

      expect(screen.queryByRole("heading", { name: m.calendar_title() })).toBeNull();
    });

    it("is known for the whole visit once it was read, however long the artist is on other pages", async () => {
      expect.assertions(1);

      vi.useFakeTimers({ shouldAdvanceTime: true });
      const { queryClient } = openCard(CONNECTED);
      await card();
      cleanup();
      await vi.advanceTimersByTimeAsync(HOUR_MS);

      expect(queryClient.getQueriesData({ queryKey: ["calendar-connection"] })).toHaveLength(1);
    });

    it("leaves no heading alone when the studio was changed in another tab", async () => {
      expect.hasAssertions();

      const { queryClient, seen } = openCard(CONNECTED, {
        search: CAME,
        routes: { [READ_CALENDAR]: refusal("studio_changed") },
      });
      await screen.findByText(m.agenda_time_off_add_title());
      await waitFor(() => {
        expect(bodies(seen, READ_CALENDAR)).toHaveLength(1);
      });
      await waitFor(() => {
        expect(queryClient.isFetching()).toBe(0);
      });

      expect(screen.queryByRole("heading", { name: m.calendar_title() })).toBeNull();
    });

    it("shows none either while it is asked again after the studio was changed", async () => {
      expect.hasAssertions();

      const second = gated(json(200, CONNECTED));
      const { queryClient, seen } = openCard(CONNECTED, {
        search: CAME,
        routes: { [READ_CALENDAR]: onceThen(refusal("studio_changed"), second.handler) },
      });
      await screen.findByText(m.agenda_time_off_add_title());
      await waitFor(() => {
        expect(queryClient.isFetching()).toBe(0);
      });
      // As coming back to the tab does.
      void queryClient.refetchQueries({ queryKey: ["calendar-connection"] });
      await waitFor(() => {
        expect(bodies(seen, READ_CALENDAR)).toHaveLength(2);
      });

      expect(screen.queryByRole("heading", { name: m.calendar_title() })).toBeNull();

      second.open();
    });

    it("keeps the card while it is asked for again, and then takes the focus to the heading", async () => {
      expect.hasAssertions();

      const second = gated(json(200, CONNECTED));
      openCard(CONNECTED, { search: CAME, routes: { [READ_CALENDAR]: failingFirst(FAILS, second.handler) } });
      await screen.findByText(m.calendar_failed(), {}, AFTER_RETRY);
      const region = await card();
      const button = pressRetry();
      await waitFor(() => {
        expect(button.getAttribute("aria-busy")).toBe("true");
      });

      expect(region.isConnected).toBe(true);
      expect(within(region).getByText(m.calendar_failed())).toBeDefined();
      expect(document.activeElement).toBe(button);

      second.open();
      await screen.findByText(m.calendar_account({ account: MAIN.id }));

      await waitFor(() => {
        expect(document.activeElement).toBe(heading());
      });
    });

    it("says it again when it fails again, and leaves the focus on the way to ask", async () => {
      expect.hasAssertions();

      openCard(CONNECTED, { search: CAME, routes: { [READ_CALENDAR]: FAILS } });
      const said = await screen.findByRole("alert", {}, AFTER_RETRY);
      const button = pressRetry();
      // Another element with the same words, or a screen reader would say nothing.
      await waitFor(() => {
        expect(said.isConnected).toBe(false);
      }, AFTER_RETRY);

      expect(screen.getByRole("alert").textContent).toBe(m.calendar_failed());
      expect(button.getAttribute("aria-busy")).toBeNull();
      expect(document.activeElement).toBe(button);
    });
  });

  describe("the calendars", () => {
    it("keep their place while they are asked for again, and then the heading has the focus", async () => {
      expect.hasAssertions();

      const second = gated(json(200, { items: [MAIN] }));
      openCard(CONNECTED, {
        routes: { [READ_LIST]: failingFirst(refusal("calendar_unavailable", 503), second.handler) },
      });
      await screen.findByText(m.calendar_unavailable(), {}, AFTER_RETRY);
      const button = pressRetry();
      await waitFor(() => {
        expect(button.getAttribute("aria-busy")).toBe("true");
      });

      expect(button.isConnected).toBe(true);
      expect(screen.getByText(m.calendar_unavailable())).toBeDefined();
      expect(document.activeElement).toBe(button);

      second.open();
      await box("Principal");

      await waitFor(() => {
        expect(document.activeElement).toBe(heading());
      });
    });

    it("do not take the focus from where the artist went meanwhile", async () => {
      expect.hasAssertions();

      const second = gated(json(200, { items: [MAIN] }));
      const { queryClient } = openCard(CONNECTED, { routes: { [READ_LIST]: failingFirst(FAILS, second.handler) } });
      await screen.findByText(m.calendar_list_failed(), {}, AFTER_RETRY);
      pressRetry();
      const elsewhere = screen.getByLabelText(m.agenda_name_label());
      elsewhere.focus();
      second.open();
      await box("Principal");
      await waitFor(() => {
        expect(queryClient.isFetching()).toBe(0);
      });

      expect(document.activeElement).toBe(elsewhere);
    });

    it("say that they did not come when the connection is still there after calendar_not_connected", async () => {
      expect.assertions(2);

      openCard(CONNECTED, {
        routes: {
          [READ_CALENDAR]: onceThen(json(200, CONNECTED), readLater),
          [READ_LIST]: refusal("calendar_not_connected"),
        },
      });

      await expect(screen.findByText(m.calendar_list_failed())).resolves.toBeDefined();
      expect(screen.queryByText(m.calendar_failed())).toBeNull();
    });

    it.each(["calendar_not_connected", "calendar_off"])(
      "say that the connection could not be read after %s, and ask for it again",
      async (code) => {
        expect.hasAssertions();

        const later = { answer: FAILS };
        const reads = onceThen(json(200, CONNECTED), (request) => later.answer(request));
        openCard(CONNECTED, { routes: { [READ_CALENDAR]: reads, [READ_LIST]: refusal(code) } });

        await expect(screen.findByText(m.calendar_failed(), {}, AFTER_RETRY)).resolves.toBeDefined();

        later.answer = json(200, NOT_CONNECTED);
        pressRetry();
        await screen.findByRole("button", { name: m.calendar_connect() });

        await waitFor(() => {
          expect(document.activeElement).toBe(heading());
        });
      },
    );
  });
});
