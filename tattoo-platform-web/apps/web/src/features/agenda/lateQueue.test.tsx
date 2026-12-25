import { screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { held } from "@/testing/stubApi.ts";

import { openAgenda } from "./agendaPagesHarness.ts";
import { OPEN, setUp, tearDown, toSend, VASCO } from "./remindersHarness.ts";

// The queue's chunk is on its way, for as long as the test takes: a slow connection.
vi.mock(import("./ReminderQueue.tsx"), async () => {
  await held().handler(new Request("http://localhost/"));
  return {};
});

describe("the queue of reminders on its way", () => {
  beforeEach(setUp);

  afterEach(tearDown);

  it("says so, as it does while its cards are", async () => {
    expect.assertions(2);

    openAgenda(OPEN, { routes: toSend([VASCO]) });
    const section = await screen.findByRole("region", { name: m.reminders_send() });

    expect(within(section).getByText(m.common_loading())).toBeDefined();
    expect(within(section).getByRole("button", { name: m.common_close() })).toBeDefined();
  });
});
