import type { QueryClient } from "@tanstack/react-query";
import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { forgetMatched, matchedNoteFor } from "@/features/clients/matchedNote.ts";
import { m } from "@/paraglide/messages.js";
import { empty, held, json, onceThen, pause, stubApi } from "@/testing/stubApi.ts";

import { intakeQuery } from "./intakeQueries.ts";
import { CLIENT_ID, lead, LEAD_ID } from "./intakesFixtures.ts";
import { openIntakes } from "./intakesHarness.ts";

// What answers out of order, or after the user has gone on, on a request's card.

const READ = `GET /intakes/${LEAD_ID}`;
const STATUS = `POST /intakes/${LEAD_ID}/status`;
const CONVERT = `POST /intakes/${LEAD_ID}/client`;
const PATH = `/app/intakes/${LEAD_ID}`;
const SETTLE_MS = 20;
/** A failed request is sent once more, a second later. */
const AFTER_A_RETRY = { timeout: 3000 };
const CHANGED = json(409, { code: "invalid_transition", message: "" });
const READY = json(200, lead());

async function settle(): Promise<void> {
  await act(async () => {
    await pause(SETTLE_MS);
  });
}

async function press(name: string): Promise<void> {
  fireEvent.click(await screen.findByRole("button", { name }));
}

function readAgain(client: QueryClient): void {
  void client.invalidateQueries({ queryKey: intakeQuery("demo", LEAD_ID).queryKey });
}

function markReplied(): void {
  fireEvent.click(screen.getByRole("button", { name: m.inbox_mark_replied() }));
}

describe("a request's card, out of order", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    forgetMatched();
  });

  it.each<[string, (client: QueryClient) => void, (client: QueryClient) => void]>([
    ["before the change was sent", readAgain, markReplied],
    ["while the change was on its way", markReplied, readAgain],
  ])("keeps the new status when a read asked for %s answers last", async (_when, first, second) => {
    expect.assertions(2);

    const older = held();
    const change = held();
    const seen = stubApi({ [READ]: onceThen(READY, older.handler), [STATUS]: change.handler });
    const { queryClient } = openIntakes(PATH);
    await screen.findByRole("button", { name: m.inbox_mark_replied() });
    first(queryClient);
    second(queryClient);
    await settle();
    change.release(Response.json(lead({ status: "replied" })));
    await screen.findByText(m.inbox_moved({ status: m.inbox_filter_replied() }));
    older.release(Response.json(lead()));
    await settle();

    expect(seen.filter(({ key }) => key === READ)).toHaveLength(2);
    expect(screen.queryByRole("button", { name: m.inbox_mark_replied() })).toBeNull();
  });

  it("does not open the client once the user has left the card, and leaves no note for later", async () => {
    expect.assertions(3);

    const answer = held();
    const seen = stubApi({
      [READ]: READY,
      [CONVERT]: answer.handler,
      "GET /intakes": json(200, { items: [], counts: { new: 0, replied: 0, booked: 0, archived: 0 } }),
    });
    const { pathname } = openIntakes(PATH);
    await press(m.client_create());
    fireEvent.click(screen.getByRole("link", { name: m.inbox_back() }));
    await screen.findByRole("heading", { level: 1, name: m.nav_intakes() });
    answer.release(Response.json({ clientId: CLIENT_ID, created: false }));
    await settle();

    expect(seen.filter(({ key }) => key === CONVERT)).toHaveLength(1);
    expect(pathname()).toBe("/app/intakes");
    expect(matchedNoteFor(CLIENT_ID)).toBe(false);
  });

  it("says that someone else changed it only once it shows how it is now", async () => {
    expect.assertions(3);

    const now = held();
    stubApi({ [READ]: onceThen(READY, now.handler), [STATUS]: CHANGED });
    openIntakes(PATH);
    await press(m.inbox_mark_replied());
    await settle();

    expect(screen.queryByRole("alert")).toBeNull();

    now.release(Response.json(lead({ status: "archived" })));

    await expect(screen.findByRole("alert")).resolves.toHaveProperty("textContent", m.inbox_changed_elsewhere());

    expect(screen.getByRole("button", { name: m.inbox_restore() })).toBeDefined();
  });

  it("asks for a reload when someone else changed it and it cannot be read again", async () => {
    expect.assertions(2);

    stubApi({ [READ]: onceThen(READY, empty(500)), [STATUS]: CHANGED });
    openIntakes(PATH);
    await press(m.inbox_mark_replied());

    const said = await screen.findByRole("alert", {}, AFTER_A_RETRY);

    expect(said.textContent).toBe(m.inbox_changed_reload());
    expect(screen.queryByText(m.inbox_changed_elsewhere())).toBeNull();
  });
});
