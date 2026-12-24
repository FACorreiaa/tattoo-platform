import { act, cleanup, screen, waitFor } from "@testing-library/react";
import type { Mock } from "vite-plus/test";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { CALENDAR_OFF } from "@/features/agenda/agendaFixtures.ts";
import { bodies, press } from "@/features/agenda/agendaHarness.ts";
import { pinClock } from "@/features/agenda/settingsHarness.ts";
import { m } from "@/paraglide/messages.js";
import { json, onceThen } from "@/testing/stubApi.ts";

import { CalendarCard } from "./CalendarCard.tsx";
import {
  BROKEN,
  card,
  CONNECTED,
  heading,
  NOT_CONNECTED,
  openCard,
  READ_CALENDAR,
  refusal,
  START,
} from "./calendarHarness.ts";

const GOOGLE = "https://accounts.google.test/o/oauth2/v2/auth?state=abc";
const TO_GOOGLE = json(200, { url: GOOGLE });

type Leave = (url: string | URL) => void;

/** Stands in for the browser leaving the page. */
function watchLeaving(): Mock<Leave> {
  const leave = vi.fn<Leave>();
  vi.spyOn(globalThis.location, "assign").mockImplementation((url) => {
    leave(url);
  });
  return leave;
}

/** The browser shows the page it had put away, as it does on the way back from Google. */
function comeBack(): void {
  const event = new Event("pageshow");
  Object.defineProperty(event, "persisted", { value: true });
  act(() => {
    globalThis.dispatchEvent(event);
  });
}

describe(CalendarCard, () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  describe("connecting", () => {
    it("says what it does and that Google will ask, then sends this tab there, once", async () => {
      expect.hasAssertions();

      const leave = watchLeaving();
      const { seen } = openCard(NOT_CONNECTED, { routes: { [START]: TO_GOOGLE } });
      const button = await screen.findByRole("button", { name: m.calendar_connect() });

      expect(screen.getByText(m.calendar_lead_sessions())).toBeDefined();
      expect(screen.getByText(m.calendar_lead_busy())).toBeDefined();
      expect(screen.getByText(m.calendar_lead_permission())).toBeDefined();

      press(m.calendar_connect());
      await waitFor(() => {
        expect(leave.mock.calls).toStrictEqual([[GOOGLE]]);
      });

      // A second address would make the first one useless while the browser is on its way to it.
      expect(button.getAttribute("aria-busy")).toBe("true");

      press(m.calendar_connect());

      expect(bodies(seen, START)).toHaveLength(1);
    });

    it("can be pressed again by someone who came back without choosing", async () => {
      expect.hasAssertions();

      const leave = watchLeaving();
      openCard(BROKEN, { routes: { [START]: TO_GOOGLE } });
      await screen.findByText(m.calendar_broken());
      press(m.calendar_reconnect());
      await waitFor(() => {
        expect(leave).toHaveBeenCalledTimes(1);
      });
      comeBack();
      press(m.calendar_reconnect());

      await waitFor(() => {
        expect(leave).toHaveBeenCalledTimes(2);
      });
    });

    it("is connected for someone who comes back to the page after it worked", async () => {
      expect.assertions(1);

      openCard(NOT_CONNECTED, {
        routes: { [READ_CALENDAR]: onceThen(json(200, NOT_CONNECTED), json(200, CONNECTED)) },
      });
      await screen.findByRole("button", { name: m.calendar_connect() });
      comeBack();

      await expect(screen.findByRole("button", { name: m.calendar_disconnect() })).resolves.toBeDefined();
    });

    it("says when it did not work, and stays", async () => {
      expect.hasAssertions();

      const leave = watchLeaving();
      openCard(NOT_CONNECTED, { routes: { [START]: onceThen(json(500, {}), TO_GOOGLE) } });
      await screen.findByRole("button", { name: m.calendar_connect() });
      press(m.calendar_connect());

      await expect(screen.findByText(m.calendar_connect_failed())).resolves.toBeDefined();
      expect(leave).not.toHaveBeenCalled();

      press(m.calendar_connect());
      await waitFor(() => {
        expect(leave).toHaveBeenCalledTimes(1);
      });
    });

    it("goes when there is nothing to connect to any more", async () => {
      expect.hasAssertions();

      openCard(NOT_CONNECTED, {
        routes: {
          [READ_CALENDAR]: onceThen(json(200, NOT_CONNECTED), json(200, CALENDAR_OFF)),
          [START]: refusal("calendar_off"),
        },
      });
      await screen.findByRole("button", { name: m.calendar_connect() });
      press(m.calendar_connect());

      await waitFor(() => {
        expect(screen.queryByRole("heading", { name: m.calendar_title() })).toBeNull();
      });
    });
  });

  describe("coming back from Google", () => {
    it.each([
      ["connected", CONNECTED, m.calendar_said_connected()],
      ["denied", NOT_CONNECTED, m.calendar_said_denied()],
      ["failed", NOT_CONNECTED, m.calendar_said_failed()],
      ["denied", BROKEN, m.calendar_said_denied()],
    ] as const)("says what came of it at the card, politely: %s", async (outcome, connection, message) => {
      expect.assertions(5);

      const { history } = openCard(connection, { search: `?calendar=${outcome}` });
      const said = await screen.findByText(message);
      const region = await card();

      expect(said.closest("output")).not.toBeNull();
      expect(region.contains(said)).toBe(true);
      expect(document.activeElement).toBe(heading());
      expect(history.location.search).toBe("");
      // The address was cleaned where it was: "back" does not lead to the message again.
      expect(history).toHaveLength(1);
    });

    it.each(["?calendar=maybe", "?calendar=1", ""])(
      "says nothing for %j, and leaves the focus alone",
      async (search) => {
        expect.assertions(3);

        const { history } = openCard(CONNECTED, { search });
        const region = await card();

        expect([...region.querySelectorAll("output")].map(({ textContent }) => textContent)).not.toContain(
          m.calendar_said_connected(),
        );
        expect(document.activeElement).toBe(document.body);
        expect(history.location.search).toBe("");
      },
    );

    it("does not say that it is connected when it is not", async () => {
      expect.assertions(2);

      openCard(NOT_CONNECTED, { search: "?calendar=connected" });

      await expect(screen.findByRole("button", { name: m.calendar_connect() })).resolves.toBeDefined();
      expect(screen.queryByText(m.calendar_said_connected())).toBeNull();
    });

    it("asks nothing of the API about it, and shows nothing, where there is no calendar", async () => {
      expect.hasAssertions();

      const { history } = openCard(CALENDAR_OFF, { search: "?calendar=failed" });
      await screen.findByText(m.agenda_time_off_add_title());

      await waitFor(() => {
        expect(history.location.search).toBe("");
      });

      expect(screen.queryByText(m.calendar_said_failed())).toBeNull();
    });
  });

  it("takes the focus when a link points at it", async () => {
    expect.hasAssertions();

    openCard(BROKEN, { search: "#agenda-calendar" });
    await card();

    await waitFor(() => {
      expect(document.activeElement).toBe(heading());
    });
  });
});
