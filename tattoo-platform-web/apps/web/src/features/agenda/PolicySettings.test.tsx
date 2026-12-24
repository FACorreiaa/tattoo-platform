import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { held, json, onceThen } from "@/testing/stubApi.ts";

import { POLICIES } from "./agendaFixtures.ts";
import { bodies, errorOf, press } from "./agendaHarness.ts";
import type { Policies } from "./policyQueries.ts";
import { PolicySettings } from "./PolicySettings.tsx";
import { pinClock, READ_POLICIES, SAVE_POLICIES, show } from "./settingsHarness.ts";

const { version: _read, ...SENT } = POLICIES;
const NEVER_SAVED = { version: 0, deposit: "", cancellation: "", minAge: 0, preCare: "", aftercare: "" };

async function type(label: string, value: string): Promise<HTMLElement> {
  const field = await screen.findByLabelText(label);
  fireEvent.change(field, { target: { value } });
  return field;
}

describe(PolicySettings, () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("starts blank for a studio that never saved any, and suggests nothing", async () => {
    expect.assertions(1);

    show("owner", { [READ_POLICIES]: json(200, NEVER_SAVED) });
    await screen.findByLabelText(m.policy_deposit());
    const labels = [
      m.policy_deposit(),
      m.policy_cancellation(),
      m.policy_min_age(),
      m.policy_pre_care(),
      m.policy_aftercare(),
    ];
    const fields = labels.map((label) => screen.getByLabelText<HTMLInputElement>(label));

    expect(fields.map(({ value, placeholder }) => value + placeholder)).toStrictEqual(["", "", "", "", ""]);
  });

  it("saves what changed over what another tab saved meanwhile", async () => {
    expect.assertions(4);

    const elsewhere = { ...POLICIES, version: 4, aftercare: "Usa creme sem perfume." };
    const stored = { ...elsewhere, version: 5, cancellation: "Avisa 48 horas antes." };
    let current: Policies = POLICIES;
    const seen = show("owner", {
      [READ_POLICIES]: () => Response.json(current),
      [SAVE_POLICIES]: json(200, stored),
    });
    await type(m.policy_cancellation(), "  Avisa 48 horas antes. ");

    expect(screen.getByLabelText(m.policy_aftercare())).toHaveProperty("value", POLICIES.aftercare);

    current = elsewhere;
    press(m.policy_save());

    await expect(screen.findByText(m.policy_saved())).resolves.toBeDefined();
    expect(bodies(seen, SAVE_POLICIES)).toStrictEqual([
      { ...SENT, aftercare: elsewhere.aftercare, cancellation: "Avisa 48 horas antes." },
    ]);
    expect(screen.getByLabelText(m.policy_aftercare())).toHaveProperty("value", elsewhere.aftercare);
  });

  it("does not send back another tab's old text, when typing went on while a save was on its way", async () => {
    expect.hasAssertions();

    const first = { ...POLICIES, version: 5, aftercare: "Usa creme sem perfume.", cancellation: "Avisa antes." };
    const waiting = held();
    let current: Policies = POLICIES;
    const seen = show("owner", {
      [READ_POLICIES]: () => Response.json(current),
      [SAVE_POLICIES]: onceThen(waiting.handler, json(200, { ...first, version: 6, preCare: "Come antes." })),
    });
    await type(m.policy_cancellation(), "Avisa antes.");
    press(m.policy_save());
    await type(m.policy_pre_care(), "Come antes.");
    current = first;
    waiting.release(Response.json(first));
    await waitFor(() => {
      expect(screen.getByLabelText(m.policy_aftercare())).toHaveProperty("value", first.aftercare);
    });

    expect(screen.getByLabelText(m.policy_pre_care())).toHaveProperty("value", "Come antes.");

    press(m.policy_save());
    await screen.findByText(m.policy_saved());
    const { version: _version, ...kept } = first;

    expect(bodies(seen, SAVE_POLICIES)[1]).toStrictEqual({ ...kept, preCare: "Come antes." });
  });

  it("makes no new version of the same policies", async () => {
    expect.assertions(2);

    const seen = show("owner");
    await screen.findByLabelText(m.policy_deposit());
    press(m.policy_save());

    await expect(screen.findByText(m.policy_saved())).resolves.toBeDefined();
    expect(bodies(seen, SAVE_POLICIES)).toStrictEqual([]);
  });

  it("takes texts and an age away", async () => {
    expect.assertions(2);

    const stored = { ...POLICIES, version: 4, deposit: "", minAge: 0 };
    const seen = show("owner", { [SAVE_POLICIES]: json(200, stored) });
    await type(m.policy_deposit(), " ");
    await type(m.policy_min_age(), "");
    press(m.policy_save());

    await expect(screen.findByText(m.policy_saved())).resolves.toBeDefined();
    expect(bodies(seen, SAVE_POLICIES)).toStrictEqual([{ ...SENT, deposit: "", minAge: 0 }]);
  });

  it.each([
    [m.policy_pre_care(), "a".repeat(2001), m.policy_error_text()],
    [m.policy_min_age(), "100", m.policy_error_min_age()],
    [m.policy_min_age(), "dezoito", m.policy_error_min_age()],
  ])("refuses what the API would, on its field: %s", async (label, value, message) => {
    expect.hasAssertions();

    const seen = show("owner");
    const field = await type(label, value);
    press(m.policy_save());

    await waitFor(() => {
      expect(errorOf(field)).toBe(message);
    });

    expect(bodies(seen, SAVE_POLICIES)).toStrictEqual([]);
  });

  it("says it when the API refuses them, or cannot be asked, and keeps what is typed", async () => {
    expect.assertions(3);

    const refused = json(422, { code: "invalid_policy", message: "" });
    show("owner", { [SAVE_POLICIES]: onceThen(refused, json(500, {})) });
    const field = await type(m.policy_deposit(), "Outro sinal.");
    press(m.policy_save());

    await expect(screen.findByText(m.policy_error())).resolves.toBeDefined();

    press(m.policy_save());

    await expect(screen.findByText(m.agenda_save_failed())).resolves.toBeDefined();
    expect(field).toHaveProperty("value", "Outro sinal.");
  });
});
