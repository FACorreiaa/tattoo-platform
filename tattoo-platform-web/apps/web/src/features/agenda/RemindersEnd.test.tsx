import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Handler } from "@/testing/stubApi.ts";
import { gated, json, onceThen, pause } from "@/testing/stubApi.ts";

import { agenda } from "./agendaFixtures.ts";
import { press } from "./agendaHarness.ts";
import { READ_AGENDA } from "./agendaPagesHarness.ts";
import { RemindersEnd } from "./RemindersEnd.tsx";
import {
  card,
  expectFocusOn,
  mark,
  NOA,
  openReminders,
  READ_QUEUE,
  setUp,
  tearDown,
  times,
  toSend,
  VASCO,
  wait,
} from "./remindersHarness.ts";

const SKIP = "Saltar";
const DONE = "Lembretes em dia";
const MORE = "Ainda há lembretes por enviar";
const NEXT = "Ver os seguintes";
const SERVER_ERROR = json(500, {});
const ONLY_NOA = json(200, { timeZone: "Europe/Madrid", reminders: [NOA] });
const NONE = json(200, { timeZone: "Europe/Madrid", reminders: [] });
const NONE_LEFT = json(200, agenda({ remindersToSend: 0 }));
/** Everything the end can say about how many are left. */
const CLAIMS = [DONE, MORE, m.reminders_none(), NEXT];

/** What the end says of them now. */
function claimed(): string[] {
  return CLAIMS.filter((words) => screen.queryByText(words) !== null);
}

/** The end of a queue that was read with Vasco alone, when Noa waits too; read again, it answers `next`. */
async function openMore(
  next: Handler,
  left = new Set<string>(),
): Promise<{ seen: Awaited<ReturnType<typeof openReminders>>["seen"] }> {
  const { seen } = await openReminders({
    ...toSend([VASCO, NOA], {}, left),
    [READ_QUEUE]: onceThen(json(200, { timeZone: "Europe/Madrid", reminders: [VASCO] }), next),
  });
  await card("Vasco Antunes");
  press(SKIP);
  await expectFocusOn(MORE);
  return { seen };
}

/** The queue at its only card, Vasco's; once he was handled, the agenda answers `after`. */
async function openLast(after: Handler): Promise<void> {
  const left = new Set<string>();
  const before = json(200, agenda({ remindersToSend: 1 }));
  await openReminders({
    ...toSend([VASCO], {}, left),
    [READ_AGENDA]: (request) => (left.has(VASCO.id) ? after(request) : before(request)),
  });
  await card("Vasco Antunes");
}

describe(RemindersEnd, () => {
  beforeEach(setUp);

  afterEach(tearDown);

  it("says that there are more, when there are, and reads them", async () => {
    expect.hasAssertions();

    const { seen } = await openMore(ONLY_NOA);

    expect(screen.queryByText(DONE)).toBeNull();
    expect(screen.queryByText(m.reminders_none())).toBeNull();

    press(NEXT);
    await expectFocusOn("Noa Lima");

    expect(screen.getByText("1 de 1")).toBeDefined();

    // Pressed twice, "Ver os seguintes" does nothing to the card that comes in its place.
    press(SKIP);
    await pause(20);

    expect(times(seen, mark(NOA))).toBe(0);

    wait();
    press(SKIP);
    await expectFocusOn(DONE);
  });

  it("ends when somebody else sent the rest meanwhile", async () => {
    expect.hasAssertions();

    const left = new Set<string>();
    await openMore(NONE, left);
    left.add(NOA.id);
    wait();
    press(NEXT);
    await expectFocusOn(DONE);

    expect(screen.getByText(m.reminders_none())).toBeDefined();
  });

  it("says why the rest could not be read, and can be asked again", async () => {
    expect.hasAssertions();

    // One answer for each try: it is tried twice by itself.
    await openMore(onceThen(SERVER_ERROR, onceThen(SERVER_ERROR, ONLY_NOA)));
    press(NEXT);
    const alert = await screen.findByRole("alert", {}, { timeout: 3000 });

    expect(alert.textContent).toBe(m.reminders_failed());
    expect(document.activeElement?.textContent).toBe(MORE);

    press(NEXT);
    await expectFocusOn("Noa Lima");

    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("claims nothing at the end until the agenda was read again", async () => {
    expect.hasAssertions();

    const counting = gated(NONE_LEFT);
    await openLast(counting.handler);
    press(SKIP);
    await waitFor(() => {
      expect(screen.queryByRole("article")).toBeNull();
    });
    await pause(20);

    expect(claimed()).toStrictEqual([]);
    expect(document.activeElement?.textContent).toBe(m.common_loading());

    counting.open();
    await expectFocusOn(DONE);
  });

  it("stops saying so when the agenda counts a new one later, and leaves the focus where it is", async () => {
    expect.hasAssertions();

    const left = new Set<string>([NOA.id]);
    const { queryClient } = await openReminders(toSend([VASCO, NOA], {}, left));
    await card("Vasco Antunes");
    press(SKIP);
    await expectFocusOn(DONE);
    screen.getByRole("button", { name: m.common_close() }).focus();
    left.delete(NOA.id);
    await queryClient.invalidateQueries({ queryKey: ["agenda"] });

    await expect(screen.findByRole("heading", { name: MORE })).resolves.toBeDefined();
    expect(claimed()).toStrictEqual([MORE, NEXT]);
    expect(document.activeElement).toBe(screen.getByRole("button", { name: m.common_close() }));
  });

  it("claims nothing at the end when the agenda could not be read again, and asks again", async () => {
    expect.hasAssertions();

    const failing = onceThen(SERVER_ERROR, onceThen(SERVER_ERROR, NONE_LEFT));
    await openLast(failing);
    press(SKIP);
    const retry = await screen.findByRole("button", { name: m.common_retry() }, { timeout: 3000 });

    expect(claimed()).toStrictEqual([]);

    fireEvent.click(retry);
    await expectFocusOn(DONE);
  });
});
