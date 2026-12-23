import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Handler, Routes, SeenRequest } from "@/testing/stubApi.ts";
import { held, json, pause } from "@/testing/stubApi.ts";

import type { SessionPatch } from "./agendaFixtures.ts";
import { agenda, OTHER, OWN, session } from "./agendaFixtures.ts";
import { bodies, plain, press } from "./agendaHarness.ts";
import { CONFIRM, DECLINE, openAgenda, READ_AGENDA, READ_SESSION, reading, TWO_ARTISTS } from "./agendaPagesHarness.ts";
import { ASKED, askers, CONFIRMED, DECLINED, INES, RECORD, requesting, requestList, TOMAS } from "./requestsHarness.ts";
import { refusal, typeField } from "./sessionHarness.ts";
import { pinClock } from "./settingsHarness.ts";

const PATH = "/app/agenda";
const TITLE = "Pedidos por responder";
const CONFIRM_INES = "Confirmar o pedido de Inês Prado";
const DECLINE_INES = "Recusar o pedido de Inês Prado";

/** Two requests, of which Inês's is answered by `write`. */
function answering(write: string, answer: unknown): Routes {
  const answered = new Set<string>();
  const send: Handler = () => {
    answered.add(session().id);
    return Response.json(answer);
  };
  return { ...requesting([ASKED, TOMAS], answered), [write]: send };
}

/** The same, where somebody else got there first and Inês's request is now `status`. */
function overtaken(write: string, status: "cancelled" | "expired"): Routes {
  const answered = new Set<string>();
  const refuse: Handler = (request) => {
    answered.add(session().id);
    return refusal("invalid_transition")(request);
  };
  return { ...requesting([ASKED, TOMAS], answered), ...reading({ ...DECLINED, status }), [write]: refuse };
}

/** The agenda of a studio with two artists, which narrows its requests to the one in the query as the API does. */
function byArtist(requests: readonly SessionPatch[]): Routes {
  const read: Handler = (request) => {
    const artistId = new URL(request.url).searchParams.get("artistId");
    const all = requests.map((each) => session(each));
    const shown = artistId === null ? all : all.filter((each) => each.artistId === artistId);
    return Response.json(agenda({ ...TWO_ARTISTS, requests: shown }));
  };
  return { [READ_AGENDA]: read };
}

async function open(routes: Routes, path = PATH): Promise<{ seen: SeenRequest[]; section: HTMLElement }> {
  const { seen } = openAgenda(path, { routes });
  return { seen, section: await screen.findByRole("region", { name: TITLE }) };
}

async function decline(): Promise<void> {
  press(DECLINE_INES);
  const dialog = await screen.findByRole("dialog");
  typeField(m.request_decline_message(), "Só em fevereiro.");
  fireEvent.click(within(dialog).getByRole("button", { name: m.request_decline_submit() }));
}

describe("the requests in the agenda", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("says of each who asks, what for, when, how to reach them, what they wrote and the time left", async () => {
    expect.assertions(4);

    const { section } = await open(requesting([ASKED, TOMAS], new Set()));
    const [first] = within(section).getAllByRole("listitem");

    expect(askers(section)).toStrictEqual([INES, "Tomás Rego"]);
    expect(plain(first?.textContent)).toContain("5 de janeiro, 11:00 – 12:00Flash pequeno");
    expect(plain(first?.textContent)).toContain("+351912345678 · ines@example.test");
    expect(plain(first?.textContent)).toMatch(/É no antebraço\..*Tempo para responder: 5 h 20 min/u);
  });

  it.each([
    ["nobody asks", {}, 0],
    ["the studio has too many to answer, though none is this artist's", { bookingPaused: true }, 1],
  ])("is there only when there is something to answer: %s", async (_what, patch, count) => {
    expect.assertions(2);

    openAgenda(PATH, { routes: requesting([], new Set(), patch) });
    await screen.findByText(m.agenda_week_empty());

    expect(screen.queryAllByText(m.requests_paused())).toHaveLength(count);
    expect(requestList(TITLE) === null).toBe(count === 0);
  });

  it("marks the one that falls on the artist's time off, and only that one", async () => {
    expect.hasAssertions();

    const { section } = await open(byArtist([ASKED, { ...TOMAS, conflict: true }]));
    const rows = within(section).getAllByRole("listitem");

    expect(rows.map((row) => within(row).queryAllByText(m.agenda_conflict()).length)).toStrictEqual([0, 1]);
  });

  it("shows one artist's when only theirs is asked for", async () => {
    expect.hasAssertions();

    const theirs = { ...TOMAS, artistId: OTHER.userId };
    const { section } = await open(byArtist([ASKED, theirs]));

    expect(plain(section.textContent)).toContain(OWN.displayName);

    fireEvent.change(screen.getByLabelText(m.agenda_artist()), { target: { value: OTHER.userId } });

    await waitFor(() => {
      expect(screen.queryByText(INES)).toBeNull();
    });

    expect(askers(await screen.findByRole("region", { name: TITLE }))).toStrictEqual(["Tomás Rego"]);
  });

  it("links to the record of a client the studio knows, who typed no contact", async () => {
    expect.assertions(2);

    const { section } = await open(requesting([{ ...ASKED, client: RECORD, contact: undefined }, TOMAS], new Set()));
    const link = within(section).getByRole("link", { name: m.request_client_open({ name: INES }) });

    expect(link.getAttribute("href")).toBe(`/app/clients/${RECORD.id}`);
    expect(within(section).queryAllByRole("link", { name: /^Ver a ficha/u })).toHaveLength(1);
  });

  describe("answered", () => {
    it.each([
      [true, m.request_client_created],
      [false, m.request_client_matched],
    ])("is confirmed once, and says whose record it is on (created: %s)", async (created, words) => {
      expect.assertions(4);

      const answer = { appointment: session(CONFIRMED), client: { ...RECORD, created } };
      const { seen, section } = await open(answering(CONFIRM, answer));
      const confirm = screen.getByRole("button", { name: CONFIRM_INES });
      fireEvent.click(confirm);
      fireEvent.click(confirm);

      await expect(screen.findByText(words())).resolves.toBeDefined();
      expect(bodies(seen, CONFIRM)).toHaveLength(1);
      expect(askers(section)).toStrictEqual(["Tomás Rego"]);
      expect(screen.getByRole("link", { name: m.request_client_open({ name: INES }) }).getAttribute("href")).toBe(
        `/app/clients/${RECORD.id}`,
      );
    });

    it("is declined with a message, and focus goes to what was done", async () => {
      expect.assertions(4);

      const { seen, section } = await open(answering(DECLINE, session(DECLINED)));
      await decline();

      await expect(screen.findByText(m.request_declined({ name: INES }))).resolves.toBeDefined();

      // Longer than the dialog takes to give focus back.
      await pause(50);

      expect(document.activeElement?.textContent).toBe(m.request_declined({ name: INES }));
      expect(bodies(seen, DECLINE)).toStrictEqual([{ message: "Só em fevereiro." }]);
      expect(askers(section)).toStrictEqual(["Tomás Rego"]);
    });

    it("still says what was done when it was the last one, and offers the message to send by hand", async () => {
      expect.hasAssertions();

      const answered = new Set<string>();
      const byHand = { ...DECLINED, contactByHand: true };
      const send: Handler = () => {
        answered.add(session().id);
        return Response.json(session(byHand));
      };
      const last = requesting([{ ...ASKED, contactByHand: true }], answered);
      const { seen } = await open({ ...last, [DECLINE]: send });
      const before = bodies(seen, READ_AGENDA).length;
      await decline();
      await waitFor(() => {
        expect(bodies(seen, READ_AGENDA).length).toBeGreaterThan(before);
      });

      await expect(screen.findByRole("button", { name: m.session_message_prepare() })).resolves.toBeDefined();
    });

    it("says when the session is from the API's answer, as it may have been moved elsewhere", async () => {
      expect.assertions(1);

      const moved = { ...CONFIRMED, startsAt: "2027-01-06T15:00:00Z", endsAt: "2027-01-06T16:00:00Z" };
      const answer = { appointment: session(moved), client: { ...RECORD, created: false } };
      await open(answering(CONFIRM, answer));
      press(CONFIRM_INES);

      await expect(
        screen.findByText("Pedido de Inês Prado confirmado: quarta-feira, 6 de janeiro, 16:00 – 17:00."),
      ).resolves.toBeDefined();
    });

    it("does not say what the list is for once it has nothing more to answer", async () => {
      expect.assertions(2);

      const answered = new Set<string>();
      const send: Handler = () => {
        answered.add(session().id);
        return Response.json(session(DECLINED));
      };
      await open({ ...requesting([ASKED], answered), [DECLINE]: send });

      expect(screen.getByText(m.requests_lead())).toBeDefined();

      await decline();
      await screen.findByText(m.request_declined({ name: INES }));

      expect(screen.queryByText(m.requests_lead())).toBeNull();
    });

    it("keeps the dialog open until the answer is in, whatever is pressed", async () => {
      expect.hasAssertions();

      const waiting = held();
      await open({ ...requesting([ASKED, TOMAS], new Set()), ...reading(ASKED), [DECLINE]: waiting.handler });
      await decline();
      const dialog = screen.getByRole("dialog");
      const close = within(dialog).getByRole("button", { name: m.common_close() });
      await waitFor(() => {
        expect(close).toHaveProperty("disabled", true);
      });
      fireEvent.click(close);
      fireEvent.keyDown(dialog, { key: "Escape" });
      await pause(50);

      expect(screen.queryByRole("dialog")).toBe(dialog);

      waiting.release(Response.json({}, { status: 500 }));

      await expect(within(dialog).findByText(m.request_answer_failed())).resolves.toBeDefined();

      await waitFor(() => {
        expect(close).toHaveProperty("disabled", false);
      });
    });

    it("gives focus back to the button when the dialog is left", async () => {
      expect.assertions(1);

      await open(requesting([ASKED], new Set()));
      press(DECLINE_INES);
      const dialog = await screen.findByRole("dialog");
      fireEvent.click(within(dialog).getByRole("button", { name: m.session_cancel_back() }));
      await pause(50);

      expect(document.activeElement).toBe(screen.getByRole("button", { name: DECLINE_INES }));
    });
  });

  describe("not answered", () => {
    it("keeps the request when the API fails", async () => {
      expect.assertions(2);

      const { section } = await open({
        ...requesting([ASKED], new Set()),
        ...reading(ASKED),
        [CONFIRM]: json(500, {}),
      });
      press(CONFIRM_INES);

      await expect(screen.findByText(`${INES}: ${m.request_answer_failed()}`)).resolves.toBeDefined();
      expect(askers(section)).toStrictEqual([INES]);
    });

    it.each([
      ["expired", m.request_was_expired],
      ["cancelled", m.request_was_cancelled],
    ] as const)("says that it was %s by then, and takes it away", async (status, words) => {
      expect.assertions(2);

      const { section } = await open(overtaken(CONFIRM, status));
      press(CONFIRM_INES);

      await expect(screen.findByText(`${INES}: ${words()}`)).resolves.toBeDefined();
      expect(askers(section)).toStrictEqual(["Tomás Rego"]);
    });

    it("closes the dialog of one that was gone by then", async () => {
      expect.assertions(2);

      const gone = json(404, { code: "appointment_not_found", message: "" });
      await open({ ...requesting([ASKED], new Set()), [DECLINE]: gone, [READ_SESSION]: gone });
      await decline();

      await expect(screen.findByText(`${INES}: ${m.session_not_found()}`)).resolves.toBeDefined();
      expect(screen.queryByRole("dialog")).toBeNull();
    });
  });
});
