import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { typeDate } from "@/testing/dateField.ts";
import type { Handler, Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json, onceThen } from "@/testing/stubApi.ts";

import { session } from "./agendaFixtures.ts";
import { bodies, press } from "./agendaHarness.ts";
import { BOOK, CANCEL, MESSAGE, MOVE, openAgenda, reading } from "./agendaPagesHarness.ts";
import { changing, openSession, OVER, refusal, typeField, WHATSAPP } from "./sessionHarness.ts";
import { pinClock } from "./settingsHarness.ts";

const CANCELLED = { status: "cancelled" } as const;
const BY_HAND = { contactByHand: true } as const;
const LATER = { startsAt: "2027-01-05T10:00:00Z", endsAt: "2027-01-05T11:00:00Z", revision: 2 };
const EARLIER = "2027-01-03";
/** The fill of the one primary button of a view. */
const PRIMARY = "bg-primary";
const TEXT = "Olá, Rita. O estúdio cancelou a tua marcação.";
const PREPARED = json(200, { text: TEXT, whatsappUrl: WHATSAPP });
const ANA = { id: "00000000-0000-4000-8000-000000000008", name: "Ana Sousa", email: "ana@example.test" };
const RUI = { id: "00000000-0000-4000-8000-000000000007", name: "Rui Costa", phone: "+351912345678" };
const SEARCH = { "GET /clients": json(200, { items: [ANA, RUI], total: 2 }) };

function box(): HTMLElement | null {
  return screen.queryByRole("checkbox", { name: m.session_tell() });
}

function untick(): void {
  fireEvent.click(screen.getByRole("checkbox", { name: m.session_tell() }));
}

/** Cancels the open session, after `inDialog` was done in the dialog that asks first. */
async function cancel(inDialog?: () => void): Promise<void> {
  press(m.session_cancel());
  const dialog = await screen.findByRole("dialog");
  inDialog?.();
  fireEvent.click(within(dialog).getByRole("button", { name: m.session_cancel() }));
  await screen.findByText(m.session_cancelled());
}

function cancelling(before: Parameters<typeof session>[0], message: Handler = PREPARED): Routes {
  const after = { ...before, ...CANCELLED };
  return { ...changing(before, after, { [CANCEL]: session(after) }), [MESSAGE]: message };
}

/** The new-session form, for a contact typed as `fill` leaves it, on `day` at 11:00. */
async function openForm(saved: Parameters<typeof session>[0], day = "2027-01-14"): Promise<SeenRequest[]> {
  const booked = json(201, { appointment: session(saved), warnings: [] });
  const { seen } = openAgenda("/app/agenda/new", { routes: { ...SEARCH, ...reading(saved), [BOOK]: booked } });
  await screen.findByRole("button", { name: m.session_book() });
  typeField(m.session_service_name_label(), "Retoque");
  typeDate(m.session_day(), day);
  typeField(m.session_time(), "11:00");
  return seen;
}

async function pick(name: string): Promise<void> {
  fireEvent.change(screen.getByRole("combobox", { name: m.session_client_label() }), { target: { value: name } });
  fireEvent.click(await screen.findByRole("option", { name: new RegExp(name, "u") }));
}

function typeContact(email?: string): void {
  press(m.session_contact_new());
  typeField(m.client_name_label(), "Rui Novo");
  typeField(m.client_phone_label(), "+351 912 345 678");
  if (email !== undefined) {
    typeField(m.client_email_label(), email);
  }
}

describe("telling the client", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  describe("by mail", () => {
    it.each([
      ["ticked", undefined, true],
      ["unticked", untick, false],
    ])("asks before a session is cancelled: %s", async (_what, inDialog, notifyClient) => {
      expect.assertions(2);

      const { seen } = await openSession(cancelling({}));
      await cancel(inDialog);

      expect(bodies(seen, CANCEL)).toStrictEqual([{ notifyClient }]);
      expect(screen.queryByRole("button", { name: m.session_message_prepare() })).toBeNull();
    });

    it.each([
      ["no mail, and the API is told so", {}, { notifyClient: false }],
      ["a message by hand, and the API decides", BY_HAND, undefined],
    ])("does not ask about a session that has started: %s", async (_what, patch, sent) => {
      expect.assertions(3);

      const { seen } = await openSession(cancelling({ ...patch, ...OVER }));
      await cancel(() => {
        expect(box()).toBeNull();
        expect(screen.queryByText(m.session_tell_hand())).toBeNull();
      });

      expect(bodies(seen, CANCEL)).toStrictEqual([sent]);
    });

    it("sends no mail about a session moved to a time that has passed", async () => {
      expect.hasAssertions();

      const answer = { appointment: session({ revision: 2 }), warnings: [] };
      const { seen } = await openSession(changing({}, { revision: 2 }, { [MOVE]: answer }));
      press(m.session_move());
      typeField(m.session_day(), EARLIER);
      press(m.agenda_artist_save());

      await waitFor(() => {
        expect(bodies(seen, MOVE)).toMatchObject([{ notifyClient: false }]);
      });
    });

    it("asks when a session moves to a time that has not passed", async () => {
      expect.hasAssertions();

      const answer = { appointment: session(LATER), warnings: [] };
      const { seen } = await openSession(changing({}, LATER, { [MOVE]: answer }));
      press(m.session_move());
      typeField(m.session_day(), EARLIER);

      expect(box()).toBeNull();

      typeField(m.session_day(), "2027-01-05");
      untick();
      press(m.agenda_artist_save());

      await waitFor(() => {
        expect(bodies(seen, MOVE)).toMatchObject([{ notifyClient: false }]);
      });
    });

    it("asks when a session is booked for a client with an email", async () => {
      expect.assertions(3);

      const seen = await openForm({});

      expect(box()).toBeNull();

      await pick("Ana Sousa");
      untick();
      press(m.session_book());

      await expect(screen.findByText(m.session_booked())).resolves.toBeDefined();
      expect(bodies(seen, BOOK)).toMatchObject([{ clientId: ANA.id, notifyClient: false }]);
    });

    it("does not ask about a session booked in the past", async () => {
      expect.assertions(3);

      const seen = await openForm({}, EARLIER);
      await pick("Ana Sousa");

      expect(box()).toBeNull();

      press(m.session_book());

      await expect(screen.findByText(m.session_booked())).resolves.toBeDefined();
      expect(bodies(seen, BOOK)).toMatchObject([{ notifyClient: false }]);
    });
  });

  describe("by hand", () => {
    it("prepares the message only on a press, once, and then opens WhatsApp or copies it", async () => {
      expect.assertions(6);

      const { seen } = await openSession(cancelling(BY_HAND));
      await cancel(() => {
        expect(box()).toBeNull();
      });

      expect(bodies(seen, MESSAGE)).toStrictEqual([]);

      const prepare = screen.getByRole("button", { name: m.session_message_prepare() });
      fireEvent.click(prepare);
      fireEvent.click(prepare);

      await expect(screen.findByText(TEXT)).resolves.toBeDefined();
      expect(screen.getByRole("link", { name: /^Enviar por WhatsApp/u }).getAttribute("href")).toBe(WHATSAPP);
      expect(screen.getByRole("button", { name: m.inbox_copy() })).toBeDefined();
      expect(bodies(seen, MESSAGE)).toStrictEqual([{ kind: "cancelled_by_studio" }]);
    });

    it("has only the text for someone without a phone", async () => {
      expect.assertions(2);

      await openSession(cancelling(BY_HAND, json(200, { text: TEXT })));
      await cancel();
      press(m.session_message_prepare());

      await expect(screen.findByText(m.session_message_no_phone())).resolves.toBeDefined();
      expect(screen.queryByRole("link", { name: /WhatsApp/u })).toBeNull();
    });

    it("says that it could not be prepared, and that the session is another now", async () => {
      expect.assertions(2);

      const [failure, outdated] = [json(500, {}), refusal("invalid_transition")];
      await openSession(cancelling(BY_HAND, onceThen(failure, outdated)));
      await cancel();
      press(m.session_message_prepare());

      await expect(screen.findByText(m.session_message_failed())).resolves.toBeDefined();

      press(m.session_message_prepare());

      await expect(screen.findByText(m.session_message_outdated())).resolves.toBeDefined();
    });

    it.each([
      ["moved", 2, "moved"],
      ["left where it was", 1, "confirmed"],
    ])("offers one message after a session is %s, about what is so", async (_what, revision, kind) => {
      expect.assertions(2);

      const after = { ...BY_HAND, ...LATER, revision };
      const answer = { appointment: session(after), warnings: [] };
      const routes = { ...changing(BY_HAND, after, { [MOVE]: answer }), [MESSAGE]: PREPARED };
      const { seen } = await openSession(routes);
      press(m.session_move());

      expect(box()).toBeNull();

      press(m.agenda_artist_save());
      await screen.findByText(m.session_moved());

      press(m.session_message_prepare());
      await screen.findByText(TEXT);

      expect(bodies(seen, MESSAGE)).toStrictEqual([{ kind }]);
    });

    it.each([
      ["a client who has no email", () => pick("Rui Costa"), m.session_tell_hand],
      [
        "a contact the studio may know",
        () => {
          typeContact();
          return Promise.resolve();
        },
        m.session_tell_maybe,
      ],
    ])("offers the message after booking for %s", async (_who, choose, hint) => {
      expect.assertions(2);

      await openForm(BY_HAND);
      await choose();

      expect(screen.getByText(hint())).toBeDefined();

      press(m.session_book());

      await expect(screen.findByRole("button", { name: m.session_message_prepare() })).resolves.toBeDefined();
    });

    it("gives the message the weight, and not the plain WhatsApp beside it", async () => {
      expect.assertions(3);

      await openSession({ ...reading({ ...BY_HAND, whatsappUrl: WHATSAPP }), [MESSAGE]: PREPARED });
      const plain = screen.getByRole("link", { name: /^Abrir WhatsApp/u });

      expect(plain.className).not.toContain(PRIMARY);

      press(m.session_message_prepare());
      const prepared = await screen.findByRole("link", { name: /^Enviar por WhatsApp/u });

      expect(prepared.className).toContain(PRIMARY);
      expect(plain.className).not.toContain(PRIMARY);
    });

    it("sends no mail for a booking that the client was not to be told of, and leaves the message at hand", async () => {
      expect.assertions(2);

      const seen = await openForm(BY_HAND);
      typeContact();
      untick();
      press(m.session_book());

      await expect(screen.findAllByRole("button", { name: m.session_message_prepare() })).resolves.toHaveLength(1);
      expect(bodies(seen, BOOK)).toMatchObject([{ notifyClient: false }]);
    });
  });
});
