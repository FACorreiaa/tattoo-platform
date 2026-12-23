import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Handler, Routes } from "@/testing/stubApi.ts";
import { json, onceThen, pause } from "@/testing/stubApi.ts";

import { session } from "./agendaFixtures.ts";
import { bodies, errorOf, press } from "./agendaHarness.ts";
import { CANCEL, CONFIRM, DECLINE, MESSAGE, MOVE, READ_SESSION, reading } from "./agendaPagesHarness.ts";
import { buttons, changing, failingOnce, openSession, refusal, typeField, WHATSAPP } from "./sessionHarness.ts";
import { pinClock } from "./settingsHarness.ts";

/** Asked for the next day; the studio has 5 h 20 min left to answer. */
const ASKED = {
  client: undefined,
  contact: { name: "Inês Prado", phone: "+351912345678", email: "ines@example.test" },
  clientNote: "É no antebraço.",
  status: "requested",
  startsAt: "2027-01-05T10:00:00Z",
  endsAt: "2027-01-05T11:00:00Z",
  expiresAt: "2027-01-04T14:20:00Z",
} as const;
const RECORD = { id: "00000000-0000-4000-8000-000000000042", name: "Inês Prado" };
const CONFIRMED = { ...ASKED, client: RECORD, status: "confirmed", expiresAt: undefined, revision: 2 } as const;
const DECLINED = { ...ASKED, status: "declined", expiresAt: undefined, revision: 2 } as const;
const BY_HAND = { contactByHand: true } as const;
const TEXT = "Olá, Inês. O estúdio não pode ficar com a tua marcação.";
const PREPARED = json(200, { text: TEXT, whatsappUrl: WHATSAPP });

function confirming(created: boolean, patch: Parameters<typeof session>[0] = {}): Routes {
  const after = { ...CONFIRMED, ...patch };
  const answer = { appointment: session(after), client: { ...RECORD, created } };
  return { ...changing({ ...ASKED, ...patch }, after, { [CONFIRM]: answer }), [MESSAGE]: PREPARED };
}

function declining(patch: Parameters<typeof session>[0] = {}): Routes {
  const after = { ...DECLINED, ...patch };
  return { ...changing({ ...ASKED, ...patch }, after, { [DECLINE]: session(after) }), [MESSAGE]: PREPARED };
}

/** A request that `write` finds as `after`: somebody else got there first. */
function overtaken(write: string, after: Parameters<typeof session>[0]): Routes {
  let current: Parameters<typeof session>[0] = ASKED;
  const refuse: Handler = (request) => {
    current = { ...ASKED, expiresAt: undefined, ...after };
    return refusal("invalid_transition")(request);
  };
  return { [READ_SESSION]: () => Response.json(session(current)), [write]: refuse };
}

function openDecline(): Promise<HTMLElement> {
  press(m.request_decline());
  return screen.findByRole("dialog");
}

function submitDecline(dialog: HTMLElement): void {
  fireEvent.click(within(dialog).getByRole("button", { name: m.request_decline_submit() }));
}

describe("a booking request on its own page", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("says who asks, how to reach them, what they wrote and how long there is to answer", async () => {
    expect.assertions(5);

    await openSession(reading({ ...ASKED, whatsappUrl: WHATSAPP }));

    expect(screen.getByText(/ines@example\.test/u)).toBeDefined();
    expect(screen.getByText("É no antebraço.")).toBeDefined();
    expect(screen.getByText(/^5\sh\s20\smin$/u)).toBeDefined();
    expect(screen.getByRole("link", { name: /WhatsApp/u })).toBeDefined();
    expect(buttons()).toStrictEqual([m.request_confirm(), m.request_decline(), m.session_move(), m.session_edit()]);
  });

  it("links once to the record of a client the studio knows, who typed no contact", async () => {
    expect.assertions(2);

    await openSession(reading({ ...ASKED, client: RECORD, contact: undefined }));
    const links = screen.getAllByRole("link").map((link) => link.getAttribute("href"));

    expect(links.filter((href) => href === `/app/clients/${RECORD.id}`)).toHaveLength(1);
    expect(screen.queryByText(m.session_contact())).toBeNull();
  });

  describe("confirmed", () => {
    it.each([
      [true, m.request_client_created],
      [false, m.request_client_matched],
    ])("says whose session it is, and links to them (created: %s)", async (created, words) => {
      expect.assertions(5);

      const { seen } = await openSession(confirming(created));
      const confirm = screen.getByRole("button", { name: m.request_confirm() });
      fireEvent.click(confirm);
      fireEvent.click(confirm);

      await expect(screen.findByText(words())).resolves.toBeDefined();
      expect(bodies(seen, CONFIRM)).toHaveLength(1);
      expect(
        screen.getByRole("link", { name: m.request_client_open({ name: RECORD.name }) }).getAttribute("href"),
      ).toBe(`/app/clients/${RECORD.id}`);
      expect(buttons()).toContain(m.session_cancel());
      expect(screen.queryByRole("button", { name: m.session_message_prepare() })).toBeNull();
    });

    it("offers the message when no mail can say it", async () => {
      expect.assertions(2);

      const { seen } = await openSession(confirming(true, BY_HAND));
      press(m.request_confirm());
      fireEvent.click(await screen.findByRole("button", { name: m.session_message_prepare() }));

      await expect(screen.findByText(TEXT)).resolves.toBeDefined();
      expect(bodies(seen, MESSAGE)).toStrictEqual([{ kind: "confirmed" }]);
    });

    it("says that it failed, and can be tried again", async () => {
      expect.assertions(2);

      await openSession({ ...confirming(true), [CONFIRM]: json(500, {}) });
      press(m.request_confirm());

      await expect(screen.findByText(m.request_answer_failed())).resolves.toBeDefined();
      expect(buttons()).toContain(m.request_confirm());
    });
  });

  describe("declined", () => {
    it("asks first, with a message to the client that may be left out", async () => {
      expect.assertions(5);

      const { seen } = await openSession(declining());
      const dialog = await openDecline();

      expect(bodies(seen, DECLINE)).toStrictEqual([]);

      typeField(m.request_decline_message(), "  Só em fevereiro.  ");
      submitDecline(dialog);

      await expect(screen.findByText(m.request_declined({ name: "Inês Prado" }))).resolves.toBeDefined();
      expect(bodies(seen, DECLINE)).toStrictEqual([{ message: "Só em fevereiro." }]);
      expect(screen.getByText(m.request_end_declined())).toBeDefined();
      expect(buttons()).toStrictEqual([]);
    });

    it("sends no message when there is none, and keeps what is typed when it fails", async () => {
      expect.assertions(4);

      const { seen } = await openSession(failingOnce(declining(), DECLINE));
      const dialog = await openDecline();
      const field = within(dialog).getByRole("textbox");
      fireEvent.change(field, { target: { value: "a".repeat(501) } });
      submitDecline(dialog);

      expect(errorOf(field)).toBe(m.request_decline_message_error());

      fireEvent.change(field, { target: { value: "  " } });
      submitDecline(dialog);

      await expect(within(dialog).findByText(m.request_answer_failed())).resolves.toBeDefined();

      submitDecline(dialog);

      await expect(screen.findByText(m.request_end_declined())).resolves.toBeDefined();
      expect(bodies(seen, DECLINE)).toStrictEqual([{}, {}]);
    });

    it("gives focus to what was done, as the button that opened the dialog is gone", async () => {
      expect.assertions(1);

      await openSession(declining());
      submitDecline(await openDecline());
      await screen.findByText(m.request_end_declined());
      // Longer than the dialog takes to give focus back.
      await pause(50);

      expect(document.activeElement?.textContent).toBe(m.request_declined({ name: "Inês Prado" }));
    });

    it("offers the message to someone without an email", async () => {
      expect.assertions(3);

      const { seen } = await openSession(declining(BY_HAND));
      const dialog = await openDecline();

      expect(within(dialog).getByText(m.request_decline_message_hand())).toBeDefined();

      submitDecline(dialog);
      fireEvent.click(await screen.findByRole("button", { name: m.session_message_prepare() }));

      await expect(screen.findByText(TEXT)).resolves.toBeDefined();
      expect(bodies(seen, MESSAGE)).toStrictEqual([{ kind: "declined" }]);
    });
  });

  it("moves without being answered, and says why a time is too soon", async () => {
    expect.assertions(3);

    const later = { ...ASKED, startsAt: "2027-01-06T10:00:00Z", endsAt: "2027-01-06T11:00:00Z", revision: 2 };
    const moved = json(200, { appointment: session(later), warnings: [] });
    const { seen } = await openSession({ ...reading(ASKED), [MOVE]: onceThen(refusal("invalid_time"), moved) });
    press(m.session_move());
    typeField(m.session_day(), "2027-01-06");
    press(m.agenda_artist_save());

    await expect(screen.findByText(m.request_error_time())).resolves.toBeDefined();

    press(m.agenda_artist_save());

    await expect(screen.findByText(m.session_moved())).resolves.toBeDefined();
    expect(bodies(seen, CANCEL)).toStrictEqual([]);
  });

  describe("over", () => {
    it.each([
      ["expired", m.request_end_expired],
      ["declined", m.request_end_declined],
    ] as const)("is %s, with nothing more to do", async (status, words) => {
      expect.assertions(3);

      await openSession(reading({ ...DECLINED, status, whatsappUrl: WHATSAPP }));

      expect(screen.getByText(words())).toBeDefined();
      expect(buttons()).toStrictEqual([]);
      expect(screen.queryByText(m.request_time_left())).toBeNull();
    });

    it("lets staff tell someone without an email that it expired", async () => {
      expect.hasAssertions();

      const over = { ...DECLINED, ...BY_HAND, status: "expired" } as const;
      const { seen } = await openSession({ ...reading(over), [MESSAGE]: PREPARED });
      press(m.session_message_prepare());

      await waitFor(() => {
        expect(bodies(seen, MESSAGE)).toStrictEqual([{ kind: "expired" }]);
      });
    });
  });

  describe("somebody else got there first", () => {
    it.each([
      ["expired", m.request_was_expired],
      ["cancelled", m.request_was_cancelled],
      ["declined", m.request_was_answered],
      ["confirmed", m.request_was_answered],
    ] as const)("says that it is %s, and shows it as it is now", async (status, words) => {
      expect.assertions(2);

      await openSession(overtaken(CONFIRM, { status }));
      press(m.request_confirm());

      await expect(screen.findByText(words())).resolves.toBeDefined();
      expect(buttons()).not.toContain(m.request_confirm());
    });

    it("closes the dialog when it was too late to decline", async () => {
      expect.assertions(2);

      await openSession(overtaken(DECLINE, { status: "expired" }));
      submitDecline(await openDecline());

      await expect(screen.findByText(m.request_was_expired())).resolves.toBeDefined();
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    it("asks for a reload when it cannot be read again", async () => {
      expect.assertions(1);

      const read = onceThen(json(200, session(ASKED)), json(500, {}));
      await openSession({ [READ_SESSION]: read, [CONFIRM]: refusal("invalid_transition") });
      press(m.request_confirm());

      await expect(screen.findByText(m.request_was_closed(), {}, { timeout: 8000 })).resolves.toBeDefined();
    }, 10_000);
  });
});
