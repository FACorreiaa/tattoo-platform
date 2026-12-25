import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { bodies, press } from "@/features/agenda/agendaHarness.ts";
import { pinClock, READ_AGENDA } from "@/features/agenda/settingsHarness.ts";
import { m } from "@/paraglide/messages.js";
import { empty, held, json } from "@/testing/stubApi.ts";

import { CalendarChoice } from "./CalendarChoice.tsx";
import {
  box,
  BROKEN,
  card,
  CONNECTED,
  disconnect,
  DISCONNECT,
  FAMILY,
  heading,
  MAIN,
  openCard,
  PRIVATE,
  READ_CALENDAR,
  READ_LIST,
  refusal,
  save,
  SAVE_CHOICE,
  toggle,
} from "./calendarHarness.ts";

describe(CalendarChoice, () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  describe("choosing", () => {
    it("saves all the ones ticked, says so until something changes, and reads the agenda again", async () => {
      expect.hasAssertions();

      const { seen } = openCard(CONNECTED, { routes: { [SAVE_CHOICE]: json(200, CONNECTED) } });
      await toggle("Pessoal");
      const before = bodies(seen, READ_AGENDA).length;
      await save();

      await expect(screen.findByText(m.calendar_choice_saved())).resolves.toBeDefined();
      expect(bodies(seen, SAVE_CHOICE)).toStrictEqual([{ busyCalendarIds: [MAIN.id, PRIVATE.id] }]);

      await waitFor(() => {
        expect(bodies(seen, READ_AGENDA).length).toBeGreaterThan(before);
      });
      await toggle("Família");

      expect(screen.queryByText(m.calendar_choice_saved())).toBeNull();
    });

    it("lets go of a calendar that is not in the account any more, with nothing touched", async () => {
      expect.assertions(2);

      const gone = { ...CONNECTED, unreadable: ["gone@example.test"] };
      const { seen } = openCard(gone, { routes: { [SAVE_CHOICE]: json(200, CONNECTED) } });
      await save();

      await expect(screen.findByText(m.calendar_choice_saved())).resolves.toBeDefined();
      expect(bodies(seen, SAVE_CHOICE)).toStrictEqual([{ busyCalendarIds: [MAIN.id] }]);
    });

    it("can choose none, and then says that none counts", async () => {
      expect.assertions(3);

      const { lastReadAt: _read, ...unread } = CONNECTED;
      const { seen } = openCard(CONNECTED, { routes: { [SAVE_CHOICE]: json(200, unread) } });
      await toggle("Principal");

      expect(screen.queryByText(m.calendar_none_chosen())).toBeNull();

      await save();

      await expect(screen.findByText(m.calendar_none_chosen())).resolves.toBeDefined();
      expect(bodies(seen, SAVE_CHOICE)).toStrictEqual([{ busyCalendarIds: [] }]);
    });

    it.each([
      [refusal("invalid_calendars", 422), m.calendar_choice_refused()],
      [refusal("calendar_unavailable", 503), m.calendar_unavailable()],
      [json(500, {}), m.agenda_save_failed()],
    ])("says why it was not saved, and keeps what was ticked", async (failure, message) => {
      expect.assertions(2);

      openCard(CONNECTED, { routes: { [SAVE_CHOICE]: failure } });
      await toggle("Pessoal");
      await save();

      await expect(screen.findByText(message)).resolves.toBeDefined();

      const kept = await box("Pessoal");

      expect(kept.getAttribute("aria-checked")).toBe("true");
    });

    it("reads the list again when a calendar in it is not there any more", async () => {
      expect.hasAssertions();

      let items = [MAIN, PRIVATE, FAMILY];
      openCard(CONNECTED, {
        routes: { [READ_LIST]: () => Response.json({ items }), [SAVE_CHOICE]: refusal("invalid_calendars", 422) },
      });
      await toggle("Pessoal");
      items = [MAIN, FAMILY];
      await save();

      await waitFor(() => {
        expect(screen.queryByRole("checkbox", { name: "Pessoal" })).toBeNull();
      });

      const kept = await box("Principal");

      expect(kept.getAttribute("aria-checked")).toBe("true");
    });

    it("is not undone by a read of the connection that began before", async () => {
      expect.hasAssertions();

      const reading = held();
      let answer = json(200, CONNECTED);
      const { queryClient } = openCard(CONNECTED, {
        routes: {
          [READ_CALENDAR]: (request) => answer(request),
          [SAVE_CHOICE]: json(200, { ...CONNECTED, unreadable: [PRIVATE.id] }),
        },
      });
      await toggle("Pessoal");
      answer = reading.handler;
      void queryClient.refetchQueries({ queryKey: ["calendar-connection"] });
      await save();
      await screen.findByText(m.calendar_choice_saved());
      reading.release(Response.json(CONNECTED));
      await waitFor(() => {
        expect(queryClient.isFetching({ queryKey: ["calendar-connection"] })).toBe(0);
      });

      expect(screen.getByText(m.calendar_unreadable({ calendar: "“Pessoal”" }))).toBeDefined();
    });

    it("becomes the reconnect state when Google ended the access meanwhile", async () => {
      expect.assertions(1);

      openCard(CONNECTED, { routes: { [SAVE_CHOICE]: refusal("calendar_needs_reauth") } });
      await toggle("Pessoal");
      await save();

      await expect(screen.findByText(m.calendar_broken())).resolves.toBeDefined();
    });
  });

  describe("disconnecting", () => {
    it("asks first, with what it means, and nothing is asked of the API when it is left", async () => {
      expect.hasAssertions();

      const { seen } = openCard(CONNECTED);
      await card();
      press(m.calendar_disconnect());
      await screen.findByRole("dialog", { name: m.calendar_disconnect_title() });

      expect(screen.getByText(m.calendar_disconnect_busy())).toBeDefined();
      expect(screen.getByText(m.calendar_disconnect_sessions())).toBeDefined();
      expect(screen.getByText(m.calendar_disconnect_studios())).toBeDefined();

      press(m.session_cancel_back());
      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });

      expect(bodies(seen, DISCONNECT)).toStrictEqual([]);
      expect(document.activeElement).toBe(screen.getByRole("button", { name: m.calendar_disconnect() }));
    });

    it("says beforehand what connecting again leaves in Google", async () => {
      expect.assertions(1);

      openCard(CONNECTED);
      await card();
      press(m.calendar_disconnect());

      await expect(screen.findByText(m.calendar_disconnect_again())).resolves.toBeDefined();
    });

    it.each([CONNECTED, BROKEN])("forgets it at once, says so and takes the focus to the card: %j", async (from) => {
      expect.hasAssertions();

      const { seen } = openCard(from, { routes: { [DISCONNECT]: empty() }, search: "?calendar=denied" });
      await screen.findByText(m.calendar_said_denied());
      const before = bodies(seen, READ_AGENDA).length;
      await disconnect();

      await expect(screen.findByText(m.calendar_said_disconnected())).resolves.toBeDefined();
      expect(screen.getByRole("button", { name: m.calendar_connect() })).toBeDefined();
      expect(screen.queryByText(m.calendar_said_denied())).toBeNull();
      expect(bodies(seen, DISCONNECT)).toHaveLength(1);

      await waitFor(() => {
        expect(document.activeElement).toBe(heading());
      });
      await waitFor(() => {
        expect(bodies(seen, READ_AGENDA).length).toBeGreaterThan(before);
      });
    });

    it("says when it did not work, and is still connected", async () => {
      expect.assertions(2);

      openCard(CONNECTED, { routes: { [DISCONNECT]: json(500, {}) } });
      await disconnect();

      await expect(screen.findByText(m.calendar_disconnect_failed())).resolves.toBeDefined();
      expect(screen.getByText(m.calendar_account({ account: MAIN.id }))).toBeDefined();
    });
  });

  describe("an answer that arrives after disconnecting", () => {
    it("does not bring the connection back: a save", async () => {
      expect.hasAssertions();

      const saving = held();
      const { queryClient } = openCard(CONNECTED, {
        routes: { [SAVE_CHOICE]: saving.handler, [DISCONNECT]: empty() },
      });
      await toggle("Pessoal");
      await save();
      await disconnect();
      await screen.findByText(m.calendar_said_disconnected());
      saving.release(Response.json(CONNECTED));
      await waitFor(() => {
        expect(queryClient.isMutating()).toBe(0);
      });

      expect(screen.getByRole("button", { name: m.calendar_connect() })).toBeDefined();
      expect(screen.queryByText(m.calendar_account({ account: MAIN.id }))).toBeNull();
    });

    it("does not say that the access ended: a save that is refused", async () => {
      expect.hasAssertions();

      const saving = held();
      const { queryClient } = openCard(CONNECTED, {
        routes: { [SAVE_CHOICE]: saving.handler, [DISCONNECT]: empty() },
      });
      await toggle("Pessoal");
      await save();
      await disconnect();
      await screen.findByText(m.calendar_said_disconnected());
      saving.release(Response.json({ code: "calendar_needs_reauth", message: "" }, { status: 409 }));
      await waitFor(() => {
        expect(queryClient.isMutating()).toBe(0);
      });

      expect(screen.getByRole("button", { name: m.calendar_connect() })).toBeDefined();
      expect(screen.queryByText(m.calendar_broken())).toBeNull();
    });

    it("does not bring the connection back: a read of it, or of the calendars", async () => {
      expect.hasAssertions();

      const reading = held();
      const listing = held();
      let answer = json(200, CONNECTED);
      const { queryClient } = openCard(CONNECTED, {
        routes: {
          [READ_CALENDAR]: (request) => answer(request),
          [READ_LIST]: listing.handler,
          [DISCONNECT]: empty(),
        },
      });
      await screen.findByText(m.calendar_account({ account: MAIN.id }));
      answer = reading.handler;
      void queryClient.refetchQueries({ queryKey: ["calendar-connection"] });
      await disconnect();
      await screen.findByText(m.calendar_said_disconnected());
      reading.release(Response.json(CONNECTED));
      listing.release(Response.json({ code: "calendar_needs_reauth", message: "" }, { status: 409 }));
      await waitFor(() => {
        expect(queryClient.isFetching()).toBe(0);
      });

      expect(screen.getByRole("button", { name: m.calendar_connect() })).toBeDefined();
      expect(screen.queryByText(m.calendar_broken())).toBeNull();
      expect(screen.queryByText(m.calendar_account({ account: MAIN.id }))).toBeNull();
    });
  });
});
