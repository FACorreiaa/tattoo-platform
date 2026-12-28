import { fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import type { Routes } from "@/testing/stubApi.ts";
import { empty, gated, pause } from "@/testing/stubApi.ts";

import { bodies, press } from "./agendaHarness.ts";
import {
  card,
  expectFocusOn,
  mark,
  NOA,
  openReminders,
  prepare,
  PREPARED,
  setUp,
  tearDown,
  TEXT,
  times,
  toSend,
  VASCO,
  wait,
} from "./remindersHarness.ts";

const PREPARE = "Preparar mensagem";
const SENT = "Enviado";
const SKIP = "Saltar";
const DONE = "Lembretes em dia";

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

describe("quick presses on the queue of reminders", () => {
  beforeEach(setUp);

  afterEach(tearDown);

  it("does one thing at a time, once, however often it is pressed", async () => {
    expect.hasAssertions();

    const preparing = gated(PREPARED);
    const marking = gated(empty());
    const { seen } = await open({ [prepare(VASCO)]: preparing.handler, [mark(VASCO)]: marking.handler });
    press(PREPARE);
    press(PREPARE);
    press(SKIP);
    preparing.open();
    await screen.findByText(TEXT);

    expect(times(seen, prepare(VASCO))).toBe(1);
    expect(times(seen, mark(VASCO))).toBe(0);

    const sent = screen.getByRole("button", { name: SENT });
    fireEvent.click(sent);
    fireEvent.click(sent);
    press(SKIP);
    marking.open();
    await expectFocusOn("Noa Lima");

    expect(bodies(seen, mark(VASCO))).toStrictEqual([{ state: "done" }]);
  });

  it("does not take a second quick press for the card that has just come", async () => {
    expect.hasAssertions();

    const { seen } = await open();
    press(SKIP);
    await expectFocusOn("Noa Lima");
    press(SKIP);
    press(PREPARE);
    wait(499);
    press(SKIP);
    await pause(20);

    expect([mark(NOA), prepare(NOA)].map((key) => times(seen, key))).toStrictEqual([0, 0]);
    expect(screen.getByRole("button", { name: SKIP }).matches("[disabled], [aria-disabled]")).toBe(false);

    wait(1);
    press(SKIP);
    await expectFocusOn(DONE);
  });

  it("does not take a second quick press on the prepared card's button either", async () => {
    expect.hasAssertions();

    const { seen } = await open();
    await prepareIt();
    press(SENT);
    await expectFocusOn("Noa Lima");
    press(PREPARE);
    await pause(20);

    expect(times(seen, prepare(NOA))).toBe(0);

    wait();
    await prepareIt();
    press(SENT);
    await expectFocusOn(DONE);
  });
});
