import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { agenda, OTHER, session } from "./agendaFixtures.ts";
import { press } from "./agendaHarness.ts";
import { answering, READ_AGENDA, TWO_ARTISTS } from "./agendaPagesHarness.ts";
import {
  card,
  NOA,
  OPEN,
  openReminders,
  READ_QUEUE,
  setUp,
  tearDown,
  times,
  toSend,
  VASCO,
} from "./remindersHarness.ts";
import { OVER } from "./sessionHarness.ts";

const AGENDA = "/app/agenda";
const SEND = "Enviar lembretes";

function headings(): string[] {
  return screen.getAllByRole("heading", { level: 2 }).map(({ textContent }) => textContent);
}

describe("the reminders to send by hand, on the agenda", () => {
  beforeEach(setUp);

  afterEach(tearDown);

  it.each([
    [1, "1 lembrete por enviar"],
    [3, "3 lembretes por enviar"],
  ])("says how many there are: %i", async (remindersToSend, words) => {
    expect.assertions(3);

    const { seen } = await openReminders(answering({ remindersToSend }), AGENDA);

    await expect(screen.findByRole("heading", { level: 2, name: words })).resolves.toBeDefined();
    expect(screen.getByRole("button", { name: SEND })).toBeDefined();
    // The queue is asked for when it is opened.
    expect(times(seen, READ_QUEUE)).toBe(0);
  });

  it("says nothing when there are none", async () => {
    expect.assertions(2);

    await openReminders(answering({ remindersToSend: 0 }), AGENDA);
    await screen.findByText(m.agenda_week_empty());

    expect(screen.queryByText(/por enviar/u)).toBeNull();
    expect(screen.queryByRole("button", { name: SEND })).toBeNull();
  });

  it("says nothing when the API is too old to count them", async () => {
    expect.assertions(2);

    // What an older build answers, to a page that is newer than it: no count at all.
    const older = { ...agenda(), remindersToSend: undefined };
    await openReminders({ ...answering({}), [READ_AGENDA]: () => Response.json(older) }, AGENDA);
    await screen.findByText(m.agenda_week_empty());

    expect(screen.queryByText(/por enviar/u)).toBeNull();
    expect(screen.queryByRole("button", { name: SEND })).toBeNull();
  });

  it("comes after the requests, and before what is to close", async () => {
    expect.assertions(1);

    const bookingPauseReason = "open_requests" as const;
    const needsOutcome = [session({ id: "over", ...OVER })];
    await openReminders(answering({ remindersToSend: 2, bookingPauseReason, needsOutcome }), AGENDA);
    await screen.findByText(m.agenda_week_empty());

    expect(headings().slice(0, 3)).toStrictEqual([m.requests_title(), "2 lembretes por enviar", m.agenda_to_close()]);
  });

  it("opens the queue in place, in the address, and closes it back to the button", async () => {
    expect.hasAssertions();

    const { history } = await openReminders(toSend([VASCO]), "/app/agenda?week=2027-01-14");
    fireEvent.click(await screen.findByRole("button", { name: SEND }));
    await card("Vasco Antunes");

    expect(history.location.search).toBe("?week=2027-01-14&reminders=open");
    expect(document.activeElement?.textContent).toBe("1 lembrete por enviar");
    expect(screen.queryByRole("button", { name: SEND })).toBeNull();

    press(m.common_close());

    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("button", { name: SEND }));
    });

    expect(history.location.search).toBe("?week=2027-01-14");
  });

  it("is open from the address, with the focus left alone", async () => {
    expect.assertions(2);

    await openReminders(toSend([VASCO]), OPEN);

    await expect(card("Vasco Antunes")).resolves.toBeDefined();
    expect(document.activeElement).toBe(document.body);
  });

  it("does not open for anything else in the address", async () => {
    expect.assertions(1);

    await openReminders(toSend([VASCO]), "/app/agenda?reminders=yes");

    await expect(screen.findByRole("button", { name: SEND })).resolves.toBeDefined();
  });

  it("stays, with its card, when the week or the artist changes", async () => {
    expect.hasAssertions();

    const { history, seen } = await openReminders(toSend([VASCO, NOA], TWO_ARTISTS));
    const shown = await card("Vasco Antunes");
    fireEvent.click(screen.getByRole("link", { name: m.agenda_next_week() }));
    await waitFor(() => {
      expect(history.location.search).toBe("?week=2027-01-11&reminders=open");
    });
    fireEvent.change(screen.getByLabelText(m.agenda_artist()), { target: { value: OTHER.userId } });
    await waitFor(() => {
      expect(new URLSearchParams(seen.at(-1)?.query).get("artistId")).toBe(OTHER.userId);
    });

    expect(history.location.search).toBe(`?week=2027-01-11&artist=${OTHER.userId}&reminders=open`);
    expect(shown.isConnected).toBe(true);
    expect(times(seen, READ_QUEUE)).toBe(1);
  });

  it("is there for every artist, as the count is the studio's", async () => {
    expect.assertions(1);

    await openReminders(answering({ ...TWO_ARTISTS, remindersToSend: 1 }), `${AGENDA}?artist=${OTHER.userId}`);

    await expect(screen.findByRole("button", { name: SEND })).resolves.toBeDefined();
  });

  it("closes to the page's title once there is nothing left to send", async () => {
    expect.hasAssertions();

    await openReminders(toSend([VASCO]));
    await card("Vasco Antunes");
    press(m.queue_skip());
    await screen.findByRole("heading", { name: "Lembretes em dia" });
    await waitFor(() => {
      expect(screen.queryByText("1 lembrete por enviar")).toBeNull();
    });
    press(m.common_close());

    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("heading", { level: 1 }));
    });
  });

  it("hands the focus to the title when the last one leaves after the queue was closed", async () => {
    expect.hasAssertions();

    const left = new Set<string>();
    const { queryClient } = await openReminders(toSend([VASCO], {}, left));
    await card("Vasco Antunes");
    press(m.common_close());
    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("button", { name: SEND }));
    });
    left.add(VASCO.id);
    await queryClient.invalidateQueries({ queryKey: ["agenda"] });

    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("heading", { level: 1 }));
    });
  });

  it("reads the queue again when it is opened again", async () => {
    expect.hasAssertions();

    const { seen } = await openReminders(toSend([VASCO, NOA]));
    await card("Vasco Antunes");
    press(m.queue_skip());
    await card("Noa Lima");
    press(m.common_close());
    fireEvent.click(await screen.findByRole("button", { name: SEND }));
    await card("Noa Lima");

    expect(times(seen, READ_QUEUE)).toBe(2);
    expect(screen.getByText("1 de 1")).toBeDefined();
    expect(times(seen, READ_AGENDA)).toBeGreaterThan(1);
  });
});
