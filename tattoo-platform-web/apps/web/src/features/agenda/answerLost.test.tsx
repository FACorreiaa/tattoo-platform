import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Handler, Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json, offline, onceThen } from "@/testing/stubApi.ts";

import type { SessionPatch } from "./agendaFixtures.ts";
import { agenda, session } from "./agendaFixtures.ts";
import { bodies, press } from "./agendaHarness.ts";
import {
  CONFIRM,
  DECLINE,
  MESSAGE,
  MOVE,
  openAgenda,
  READ_AGENDA,
  READ_SESSION,
  reading,
} from "./agendaPagesHarness.ts";
import { ASKED, askers, CONFIRMED, DECLINED, INES } from "./requestsHarness.ts";
import { buttons, openSession, OVER, refusal, typeField } from "./sessionHarness.ts";
import { pinClock } from "./settingsHarness.ts";

const TITLE = "Pedidos por responder";
const CONFIRM_INES = "Confirmar o pedido de Inês Prado";
const DECLINE_INES = "Recusar o pedido de Inês Prado";
const WAS_CONFIRMED = "Pedido de Inês Prado confirmado: terça-feira, 5 de janeiro, 11:00 – 12:00.";
const BY_HAND = { contactByHand: true } as const;
const FAILED = json(500, {});
const FAILURE = /Não foi possível responder/u;
const TEXT = "Olá, Inês.";

interface Written {
  /** The session as the API has it once `write` was sent. */
  after?: SessionPatch;
  /** What the write is answered with, whatever came of it. */
  answer?: Handler;
}

/** A request with no email, in the list and on its page, that `write` leaves as `after` though its answer says otherwise. */
function losing(write: string, { after = {}, answer = FAILED }: Written): Routes {
  let current: SessionPatch = { ...ASKED, ...BY_HAND };
  const send: Handler = (request) => {
    current = { ...current, ...after };
    return answer(request);
  };
  return {
    [READ_AGENDA]: () => {
      const now = session(current);
      return Response.json(agenda({ requests: now.status === "requested" ? [now] : [] }));
    },
    [READ_SESSION]: () => Response.json(session(current)),
    [write]: send,
    [MESSAGE]: json(200, { text: TEXT }),
  };
}

async function openList(routes: Routes): Promise<{ seen: SeenRequest[]; section: HTMLElement }> {
  const { seen } = openAgenda("/app/agenda", { routes });
  return { seen, section: await screen.findByRole("region", { name: TITLE }) };
}

async function decline(opener: string): Promise<HTMLElement> {
  press(opener);
  const dialog = await screen.findByRole("dialog");
  fireEvent.click(within(dialog).getByRole("button", { name: m.request_decline_submit() }));
  return dialog;
}

/** Asks for the message to send by hand, and gives the kinds asked for. */
async function prepare(seen: readonly SeenRequest[]): Promise<unknown[]> {
  fireEvent.click(await screen.findByRole("button", { name: m.session_message_prepare() }));
  await screen.findByText(TEXT);
  return bodies(seen, MESSAGE);
}

describe("an answer to a request whose own answer was lost", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  describe("in the list", () => {
    it.each([
      ["a 500", FAILED],
      ["no connection", offline],
    ])("says that it was confirmed, and offers the message: %s", async (_what, answer) => {
      expect.assertions(4);

      const { seen, section } = await openList(losing(CONFIRM, { after: CONFIRMED, answer }));
      press(CONFIRM_INES);

      await expect(screen.findByText(WAS_CONFIRMED)).resolves.toBeDefined();
      expect(askers(section)).toStrictEqual([]);
      expect(screen.queryByText(FAILURE)).toBeNull();
      await expect(prepare(seen)).resolves.toStrictEqual([{ kind: "confirmed" }]);
    });

    it("says that it was declined, closes the dialog and offers the message", async () => {
      expect.assertions(3);

      const { seen } = await openList(losing(DECLINE, { after: DECLINED }));
      await decline(DECLINE_INES);

      await expect(screen.findByText(m.request_declined({ name: INES }))).resolves.toBeDefined();
      expect(screen.queryByRole("dialog")).toBeNull();
      await expect(prepare(seen)).resolves.toStrictEqual([{ kind: "declined" }]);
    });

    it("keeps the request and the error when it is still open", async () => {
      expect.assertions(2);

      const { section } = await openList(losing(CONFIRM, {}));
      press(CONFIRM_INES);

      await expect(screen.findByText(`${INES}: ${m.request_answer_failed()}`)).resolves.toBeDefined();
      expect(within(section).getByRole("button", { name: CONFIRM_INES })).toBeDefined();
    });

    it("offers the message of one that somebody had answered, or that ran out", async () => {
      expect.assertions(2);

      const answer = refusal("invalid_transition");
      const { seen } = await openList(losing(CONFIRM, { after: { ...DECLINED, status: "expired" }, answer }));
      press(CONFIRM_INES);

      await expect(screen.findByText(`${INES}: ${m.request_was_expired()}`)).resolves.toBeDefined();
      await expect(prepare(seen)).resolves.toStrictEqual([{ kind: "expired" }]);
    });
  });

  describe("on its page", () => {
    it("says that it was confirmed, and offers the message", async () => {
      expect.assertions(4);

      const { seen } = await openSession(losing(CONFIRM, { after: CONFIRMED }));
      press(m.request_confirm());

      await expect(screen.findByText(WAS_CONFIRMED)).resolves.toBeDefined();
      expect(screen.queryByText(m.request_answer_failed())).toBeNull();
      expect(screen.getAllByRole("button", { name: m.session_message_prepare() })).toHaveLength(1);
      await expect(prepare(seen)).resolves.toStrictEqual([{ kind: "confirmed" }]);
    });

    it("says that it was declined, and closes the dialog", async () => {
      expect.assertions(3);

      await openSession(losing(DECLINE, { after: DECLINED }));
      await decline(m.request_decline());

      await expect(screen.findByText(m.request_declined({ name: INES }))).resolves.toBeDefined();
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(screen.getAllByRole("button", { name: m.session_message_prepare() })).toHaveLength(1);
    });

    it("keeps the buttons and says that it failed when it is still open", async () => {
      expect.assertions(2);

      await openSession(losing(CONFIRM, {}));
      press(m.request_confirm());

      await expect(screen.findByText(m.request_answer_failed())).resolves.toBeDefined();
      expect(buttons()).toContain(m.request_confirm());
    });
  });
});

describe("the message on the page of a confirmed session", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("is there whenever the page is opened, for a client without an email", async () => {
    expect.assertions(1);

    const { seen } = await openSession({ ...reading(BY_HAND), [MESSAGE]: json(200, { text: TEXT }) });

    await expect(prepare(seen)).resolves.toStrictEqual([{ kind: "confirmed" }]);
  });

  it.each([
    ["one with an email", {}],
    ["a session that has started", { ...BY_HAND, ...OVER }],
  ])("is not there for %s", async (_what, patch) => {
    expect.assertions(1);

    await openSession(reading(patch));

    expect(buttons()).not.toContain(m.session_message_prepare());
  });

  it("is taken back when the session changes elsewhere, as it would be the old one", async () => {
    expect.hasAssertions();

    const later = { ...BY_HAND, startsAt: "2027-01-05T10:00:00Z", endsAt: "2027-01-05T11:00:00Z", revision: 2 };
    const read = onceThen(json(200, session(BY_HAND)), json(200, session(later)));
    const { seen, queryClient } = await openSession({ [READ_SESSION]: read, [MESSAGE]: json(200, { text: TEXT }) });
    await prepare(seen);
    void queryClient.invalidateQueries();

    await waitFor(() => {
      expect(screen.queryByText(TEXT)).toBeNull();
    });
  });

  it("is taken back from what was just done too, and a new one is offered in its place", async () => {
    expect.hasAssertions();

    let current = session(BY_HAND);
    const at = (day: string, revision: number): SessionPatch => ({
      ...BY_HAND,
      startsAt: `${day}T10:00:00Z`,
      endsAt: `${day}T11:00:00Z`,
      revision,
    });
    const move: Handler = () => {
      current = session(at("2027-01-06", 2));
      return Response.json({ appointment: current, warnings: [] });
    };
    const { seen, queryClient } = await openSession({
      [READ_SESSION]: () => Response.json(current),
      [MOVE]: move,
      [MESSAGE]: json(200, { text: TEXT }),
    });
    press(m.session_move());
    typeField(m.session_day(), "2027-01-06");
    press(m.agenda_artist_save());
    await screen.findByText(m.session_moved());
    await prepare(seen);

    expect(buttons()).not.toContain(m.session_message_prepare());

    // The same session read again keeps it.
    await act(() => queryClient.invalidateQueries());

    expect(screen.queryByText(TEXT)).not.toBeNull();

    current = session(at("2027-01-07", 3));
    void queryClient.invalidateQueries();
    await waitFor(() => {
      expect(screen.queryByText(TEXT)).toBeNull();
    });

    await expect(prepare(seen)).resolves.toStrictEqual([{ kind: "moved" }, { kind: "confirmed" }]);
  });
});
