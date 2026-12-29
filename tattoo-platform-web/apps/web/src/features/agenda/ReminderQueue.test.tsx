import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Routes } from "@/testing/stubApi.ts";
import { empty, held, json, onceThen } from "@/testing/stubApi.ts";

import { bodies, plain, press } from "./agendaHarness.ts";
import { READ_AGENDA } from "./agendaPagesHarness.ts";
import type { Reminder } from "./reminderQueries.ts";
import { ReminderQueue } from "./ReminderQueue.tsx";
import {
  BIA,
  card,
  expectFocusOn,
  mark,
  NOA,
  openReminders,
  prepare,
  PREPARED,
  READ_QUEUE,
  refuse,
  setUp,
  tearDown,
  TEXT,
  times,
  toSend,
  VASCO,
  wait,
  ZE,
} from "./remindersHarness.ts";
import { WHATSAPP } from "./sessionHarness.ts";

const PREPARE = "Preparar mensagem";
const SENT = "Enviado";
const SKIP = "Saltar";
const DONE = "Mensagens em dia";
const NOT_NEEDED = "Vasco Antunes: esta mensagem já não precisa de ser enviada.";
const SERVER_ERROR = json(500, {});
/** The class of the one vermilion button of a screen. */
const INK = /(?:^|\s)bg-primary(?:\s|$)/u;

/** The queue of Vasco and Noa at Vasco's card, where `key` answers `answer`. */
async function open(routes: Routes = {}): Promise<{ seen: Awaited<ReturnType<typeof openReminders>>["seen"] }> {
  const { seen } = await openReminders({ ...toSend([VASCO, NOA]), ...routes });
  await card("Vasco Antunes");
  return { seen };
}

async function prepareIt(): Promise<void> {
  press(PREPARE);
  await screen.findByText(TEXT);
}

describe(ReminderQueue, () => {
  beforeEach(setUp);

  afterEach(tearDown);

  it.each([
    [VASCO, ["Lembrete de 24 horas", "Flash pequeno · terça-feira, 5 de janeiro, 17:00 – 18:00", "+351912345678"]],
    [NOA, ["Lembrete de 48 horas", "Sessão longa · quarta-feira, 6 de janeiro, 11:00 – 13:30"]],
    [ZE, ["Cuidados depois da sessão", "Flash pequeno · domingo, 3 de janeiro, 11:00 – 12:00", "+351912345678"]],
    [BIA, ["Pedido que expirou sem resposta", "Flash pequeno · terça-feira, 5 de janeiro, 11:00 – 12:00", "@bia.reis"]],
    [
      { ...BIA, phone: "+351912345678" },
      [
        "Pedido que expirou sem resposta",
        "Flash pequeno · terça-feira, 5 de janeiro, 11:00 – 12:00",
        "+351912345678 · @bia.reis",
      ],
    ],
  ] satisfies [Reminder, string[]][])("says who, what and when, in the studio's time: %o", async (reminder, facts) => {
    expect.assertions(2);

    await openReminders(toSend([reminder]));
    const shown = await card(reminder.clientName);

    expect([...shown.querySelectorAll("p")].map(({ textContent }) => plain(textContent))).toStrictEqual(facts);
    expect(screen.getByText("1 de 1")).toBeDefined();
  });

  it("prepares the message only when asked, with the ways to send it", async () => {
    expect.assertions(5);

    const { seen } = await open();

    expect(times(seen, prepare(VASCO))).toBe(0);
    expect(screen.queryByRole("button", { name: SENT })).toBeNull();

    await prepareIt();

    expect(screen.getByRole("link", { name: /^Enviar por WhatsApp/u }).getAttribute("href")).toBe(WHATSAPP);
    expect(screen.getByRole("button", { name: m.inbox_copy() })).toBeDefined();
    expect(screen.queryByRole("button", { name: PREPARE })).toBeNull();
  });

  it("only has the text to copy when there is no phone", async () => {
    expect.assertions(3);

    await openReminders({ ...toSend([NOA]), [prepare(NOA)]: json(200, { text: TEXT }) });
    await card("Noa Lima");
    await prepareIt();

    expect(screen.getByText(m.session_message_no_phone())).toBeDefined();
    expect(screen.getByRole("button", { name: m.inbox_copy() })).toBeDefined();
    expect(within(await card("Noa Lima")).queryByRole("link")).toBeNull();
  });

  it("goes through the queue one at a time, with the focus on each name and then on the end", async () => {
    expect.hasAssertions();

    const { seen } = await open();
    await prepareIt();
    press(SENT);
    await expectFocusOn("Noa Lima");

    expect(bodies(seen, mark(VASCO))).toStrictEqual([{ state: "done" }]);
    expect(screen.getByText("2 de 2")).toBeDefined();
    await expect(screen.findByRole("heading", { name: "1 mensagem por enviar" })).resolves.toBeDefined();

    wait();
    press(SKIP);
    await expectFocusOn(DONE);

    expect(bodies(seen, mark(NOA))).toStrictEqual([{ state: "skipped" }]);

    // The line and "2 de 2" are both gone.
    await waitFor(() => {
      expect(screen.queryByText(/ de 2$|mensage(?:m|ns) por enviar$/u)).toBeNull();
    });

    // Set aside here: the queue itself is read once.
    expect(times(seen, READ_QUEUE)).toBe(1);
  });

  it.each([
    { button: PREPARE, asks: prepare(VASCO), status: 404, code: "reminder_not_found" },
    { button: PREPARE, asks: prepare(VASCO), status: 409, code: "invalid_transition" },
    { button: SKIP, asks: mark(VASCO), status: 404, code: "reminder_not_found" },
    { button: SKIP, asks: mark(VASCO), status: 409, code: "invalid_transition" },
  ])("moves on, saying so, from one that is no longer to be sent: $button, $code", async (refused) => {
    expect.hasAssertions();

    const { button, asks, status, code } = refused;
    const left = new Set<string>();
    const { seen } = await open({
      ...toSend([VASCO, NOA], {}, left),
      [asks]: (request) => {
        left.add(VASCO.id);
        return refuse(status, code)(request);
      },
    });
    const reads = times(seen, READ_AGENDA);
    press(button);
    await expectFocusOn("Noa Lima");

    expect(screen.getByText(NOT_NEEDED)).toBeDefined();
    expect(screen.queryByRole("alert")).toBeNull();

    await waitFor(() => {
      expect(times(seen, READ_AGENDA)).toBeGreaterThan(reads);
    });

    wait();
    press(SKIP);
    await expectFocusOn(DONE);

    expect(screen.queryByText(NOT_NEEDED)).toBeNull();
  });

  it("has a place for the note from the start, and ties it to the name that takes the focus", async () => {
    expect.assertions(5);

    const waiting = held();
    const gone = refuse(404, "reminder_not_found");
    await openReminders({ ...toSend([VASCO, NOA]), [READ_QUEUE]: waiting.handler, [mark(VASCO)]: gone });
    await screen.findByText(m.agenda_week_empty());
    const note = document.querySelector("output#reminders-note");

    expect(note?.textContent).toBe("");
    expect(note?.className).not.toContain("hidden");

    waiting.release(Response.json({ timeZone: "Europe/Madrid", reminders: [VASCO, NOA] }));
    const first = within(await card("Vasco Antunes")).getByRole("heading");

    expect(first.hasAttribute("aria-describedby")).toBe(false);

    press(SKIP);
    await card("Noa Lima");

    // The same element, which was there before its words.
    expect(note?.textContent).toBe(NOT_NEEDED);
    expect(screen.getByRole("heading", { name: "Noa Lima" }).getAttribute("aria-describedby")).toBe(note?.id);
  });

  it("leaves the page's one vermilion button to a new session", async () => {
    expect.assertions(3);

    await open();

    expect(within(await card("Vasco Antunes")).getByRole("button", { name: PREPARE }).className).not.toMatch(INK);

    await prepareIt();

    expect(screen.getByRole("link", { name: /^Enviar por WhatsApp/u }).className).not.toMatch(INK);
    expect(screen.getByRole("link", { name: m.session_new() }).className).toMatch(INK);
  });

  it("stays on the card with why a message could not be prepared, and tries again", async () => {
    expect.assertions(2);

    await open({ [prepare(VASCO)]: onceThen(SERVER_ERROR, PREPARED) });
    press(PREPARE);
    const alert = await screen.findByRole("alert");

    expect(alert.textContent).toBe(m.session_message_failed());

    await prepareIt();

    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("stays on the card, with its message, when it could not be marked, and tries again", async () => {
    expect.hasAssertions();

    await open({ [mark(VASCO)]: onceThen(SERVER_ERROR, empty()) });
    await prepareIt();
    press(SENT);
    const alert = await screen.findByRole("alert");

    expect(alert.textContent).toBe(m.agenda_save_failed());
    expect(screen.getByText(TEXT)).toBeDefined();

    press(SENT);
    await expectFocusOn("Noa Lima");
  });

  it("says nothing of its own when the studio was switched in another tab, and stays", async () => {
    expect.hasAssertions();

    const { seen } = await open({ [mark(VASCO)]: refuse(409, "studio_changed") });
    press(SKIP);
    await waitFor(() => {
      expect(screen.getByRole("button", { name: SKIP }).getAttribute("aria-disabled")).not.toBe("true");
      expect(times(seen, mark(VASCO))).toBe(1);
    });

    expect(screen.queryByRole("alert")).toBeNull();
    await expect(card("Vasco Antunes")).resolves.toBeDefined();
  });

  it("shows that it is on its way, then why it could not be read, and asks again", async () => {
    expect.assertions(3);

    const waiting = held();
    const queue = json(200, { timeZone: "Europe/Madrid", reminders: [VASCO] });
    await openReminders({ ...toSend([VASCO]), [READ_QUEUE]: onceThen(waiting.handler, onceThen(SERVER_ERROR, queue)) });
    await screen.findByText(m.agenda_week_empty());

    expect(screen.getByText(m.common_loading())).toBeDefined();

    waiting.release(Response.json({}, { status: 500 }));
    // After its own one retry.
    const retry = await screen.findByRole("button", { name: m.common_retry() }, { timeout: 3000 });

    expect(screen.getByRole("alert").textContent).toBe("Não foi possível carregar as mensagens.");

    fireEvent.click(retry);

    await expect(card("Vasco Antunes")).resolves.toBeDefined();
  });

  it("says that there are none when the address opens an empty queue", async () => {
    expect.assertions(2);

    await openReminders(toSend([]));

    await expect(screen.findByText("Não há mensagens para enviar.")).resolves.toBeDefined();
    expect(screen.getByRole("button", { name: m.common_close() })).toBeDefined();
  });
});
