import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Handler, Routes } from "@/testing/stubApi.ts";
import { json, offline } from "@/testing/stubApi.ts";

import type { SessionPatch } from "./agendaFixtures.ts";
import { agenda, session } from "./agendaFixtures.ts";
import { press } from "./agendaHarness.ts";
import { CONFIRM, DECLINE, openAgenda, READ_AGENDA, READ_SESSION } from "./agendaPagesHarness.ts";
import { ASKED, askers, CONFIRMED, DECLINED, INES, TOMAS } from "./requestsHarness.ts";
import { openSession, refusal, typeField } from "./sessionHarness.ts";
import { pinClock } from "./settingsHarness.ts";

// Somebody else answered first, and the answer given here did not count.

const LIST = "Pedidos por responder";
const WAS_CONFIRMED = "Alguém do estúdio já tinha confirmado este pedido. A tua resposta não contou.";
const WAS_DECLINED = "Alguém do estúdio já tinha recusado este pedido. A tua resposta não contou.";
const UNSENT = "A mensagem que escreveste não foi enviada:";
const UNSURE = "A mensagem que escreveste pode não ter sido enviada:";
const WORDS = "Só em fevereiro.\nEscreve-me nessa altura.";

interface First {
  /** What the request had become when the answer given here arrived. */
  after: SessionPatch;
  /** What that answer was answered with. */
  answer?: Handler;
}

/** Inês's request, which `write` finds as `after`, and one more. */
function crossing(write: string, { after, answer = json(500, {}) }: First): Routes {
  let current: SessionPatch = ASKED;
  const send: Handler = (request) => {
    current = after;
    return answer(request);
  };
  return {
    [READ_AGENDA]: () => {
      const open = [session(current), session(TOMAS)].filter(({ status }) => status === "requested");
      return Response.json(agenda({ requests: open }));
    },
    [READ_SESSION]: () => Response.json(session(current)),
    [write]: send,
  };
}

async function decline(opener: string, words: string): Promise<void> {
  press(opener);
  const dialog = await screen.findByRole("dialog");
  typeField(m.request_decline_message(), words);
  fireEvent.click(within(dialog).getByRole("button", { name: m.request_decline_submit() }));
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
}

/** The message shown as not sent, as it was typed; undefined when there is none. */
function kept(lead: string): string | null | undefined {
  return screen.queryByText(lead)?.nextElementSibling?.textContent;
}

describe("an answer that somebody else's overtook", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  describe("in the list", () => {
    it("says that a yes did not count when its answer was lost and the request was declined", async () => {
      expect.assertions(2);

      openAgenda("/app/agenda", { routes: crossing(CONFIRM, { after: DECLINED, answer: offline }) });
      const section = await screen.findByRole("region", { name: LIST });
      press(m.request_confirm_named({ name: INES }));

      await expect(screen.findByText(`${INES}: ${WAS_DECLINED}`)).resolves.toBeDefined();
      expect(askers(section)).toStrictEqual(["Tomás Rego"]);
    });

    it("says the same of a no, and keeps the message that was typed also after the next answer", async () => {
      expect.hasAssertions();

      openAgenda("/app/agenda", { routes: crossing(DECLINE, { after: CONFIRMED }) });
      await screen.findByRole("region", { name: LIST });
      await decline(m.request_decline_named({ name: INES }), `  ${WORDS} `);

      await expect(screen.findByText(`${INES}: ${WAS_CONFIRMED}`)).resolves.toBeDefined();
      expect(kept(UNSENT)).toBe(WORDS);

      // Not stubbed, so it fails, and there is something else to say.
      press(m.request_confirm_named({ name: "Tomás Rego" }));
      await screen.findByText(/^Tomás Rego: /u);

      expect(kept(UNSENT)).toBe(WORDS);
    });
  });

  describe("on its page", () => {
    it("says that a yes did not count when the request was declined", async () => {
      expect.assertions(2);

      await openSession(crossing(CONFIRM, { after: DECLINED }));
      press(m.request_confirm());

      await expect(screen.findByText(WAS_DECLINED)).resolves.toBeDefined();
      expect(screen.queryByText(m.request_end_declined())).not.toBeNull();
    });

    it("says the same of a no, and keeps the message that was typed", async () => {
      expect.hasAssertions();

      await openSession(crossing(DECLINE, { after: CONFIRMED }));
      await decline(m.request_decline(), WORDS);

      await expect(screen.findByText(WAS_CONFIRMED)).resolves.toBeDefined();
      expect(kept(UNSENT)).toBe(WORDS);
    });

    it.each([
      ["expired", { status: "expired", words: m.request_was_expired, lead: UNSENT }],
      // The first try may have been stored, and only its answer lost.
      ["declined, perhaps by an earlier try", { status: "declined", words: m.request_was_answered, lead: UNSURE }],
    ] as const)("keeps the message of a no that the API refuses, as the request is %s", async (_what, first) => {
      expect.hasAssertions();

      const after = { ...DECLINED, status: first.status };
      await openSession(crossing(DECLINE, { after, answer: refusal("invalid_transition") }));
      await decline(m.request_decline(), WORDS);

      await expect(screen.findByText(first.words())).resolves.toBeDefined();
      expect(kept(first.lead)).toBe(WORDS);
    });

    it("has no message to keep when none was typed", async () => {
      expect.hasAssertions();

      await openSession(crossing(DECLINE, { after: CONFIRMED }));
      await decline(m.request_decline(), "  ");

      await expect(screen.findByText(WAS_CONFIRMED)).resolves.toBeDefined();
      expect(screen.queryByText(UNSENT)).toBeNull();
    });
  });
});
