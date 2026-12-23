import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import type { Routes, SeenRequest } from "@/testing/stubApi.ts";
import { offline, onceThen } from "@/testing/stubApi.ts";

import { readDraft } from "./draftStorage.ts";
import {
  bodies,
  INTAKE,
  keepDraft,
  KNOWN,
  on,
  press,
  refuse,
  rules,
  SESSIONS,
  settle,
  STUDIO_NAME,
  SUBMIT,
  visit,
  VISITOR,
} from "./intakeHarness.ts";

/** Opens a finished draft at its summary, and sends it once. */
async function send(routes: Routes): Promise<SeenRequest[]> {
  const seen = visit(routes, "#summary");
  await on(m.intake_step_summary());
  press(m.intake_submit());
  await settle();
  return seen;
}

describe("an intake the API refuses", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("goes to the step of the field, says it there and focuses it", async () => {
    expect.assertions(3);

    keepDraft();
    await send({ [SUBMIT]: refuse(422, "invalid_phone") });
    await on(m.intake_step_contact());

    expect(screen.getByText(m.intake_phone_error())).toBeDefined();
    expect(document.activeElement).toBe(screen.getByLabelText(m.intake_phone_label()));
    expect(readDraft("demo").idea).toBe("Uma andorinha em voo.");
  });

  it.each([
    ["too many requests", refuse(429, "too_many_intakes"), (): string => m.intake_error_too_many()],
    ["a request it cannot read", refuse(400, "invalid_request"), (): string => m.intake_error_request()],
    ["a server error", refuse(500, "internal"), (): string => m.intake_error_failed()],
    ["no answer", offline, (): string => m.intake_error_failed()],
  ])("says %s on the summary, keeps the answers, and sends nothing again by itself", async (_name, answer, text) => {
    expect.assertions(3);

    keepDraft();
    const seen = await send({ [SUBMIT]: answer });

    expect(screen.getByRole("alert").textContent).toBe(text());
    expect(bodies(seen, SUBMIT)).toHaveLength(1);
    expect(readDraft("demo").name).toBe("Ana Silva");
  });

  it("asks for the images again when their session is over, and never sends the lead without them", async () => {
    expect.assertions(4);

    keepDraft({ token: "old", references: ["m1"] });
    const seen = await send({ [SUBMIT]: refuse(401, "intake_session_invalid") });
    await on(m.intake_step_idea());

    expect(screen.getByText(m.intake_refs_lost())).toBeDefined();
    expect(bodies(seen, SUBMIT)).toHaveLength(1);
    expect(readDraft("demo")).toMatchObject({ references: [], idea: "Uma andorinha em voo." });
    expect(readDraft("demo").token).toBeUndefined();
  });

  it("starts a new session for an intake without images when the visitor sends it again", async () => {
    expect.assertions(4);

    keepDraft({ token: "old" });
    const seen = await send({
      [SUBMIT]: onceThen(refuse(401, "intake_session_invalid"), refuse(429, "too_many_intakes")),
    });

    expect(screen.getByRole("alert").textContent).toBe(m.intake_error_session());
    expect(bodies(seen, SUBMIT)).toHaveLength(1);

    press(m.intake_submit());
    await settle();

    expect(bodies(seen, SUBMIT)).toHaveLength(2);
    expect(bodies(seen, SESSIONS)).toHaveLength(1);
  });

  it("asks for the images again when the studio does not have them", async () => {
    expect.assertions(2);

    keepDraft({ token: "tok", references: ["m1"] });
    await send({ [SUBMIT]: refuse(422, "reference_not_found") });
    await on(m.intake_step_idea());

    expect(screen.getByText(m.intake_refs_missing())).toBeDefined();
    expect(readDraft("demo").references).toStrictEqual([]);
  });

  it("asks to confirm the studio's new minimum", async () => {
    expect.assertions(3);

    keepDraft();
    let minimum = 6000;
    await send({
      [INTAKE]: (request) => rules({ minSessionCents: minimum })(request),
      [SUBMIT]: (request) => {
        minimum = 9000;
        return refuse(422, "minimum_not_acknowledged")(request);
      },
    });
    await on(m.intake_step_size());

    expect(screen.getByText(m.intake_minimum_error())).toBeDefined();
    expect(screen.getByRole("checkbox").getAttribute("aria-checked")).toBe("false");
    expect(screen.getByRole("checkbox").closest("label")?.textContent).toContain("90");
  });

  it("says no when the studio stopped taking this work meanwhile", async () => {
    expect.assertions(2);

    keepDraft();
    await send({ [SUBMIT]: refuse(422, "declined_placement") });

    const zone = m.intake_zone_forearm();

    await expect(on(m.intake_declined_title({ studio: STUDIO_NAME }))).resolves.toBeDefined();
    expect(screen.getByText(m.intake_declined_placement({ zone }))).toBeDefined();
  });

  it("asks a client whose personal link stopped working for a contact", async () => {
    expect.assertions(3);

    keepDraft({ name: "", phone: "" });
    await send({ [VISITOR]: KNOWN, [SUBMIT]: refuse(422, "contact_required") });
    await on(m.intake_step_contact());

    expect(screen.getByText(m.intake_known_gone())).toBeDefined();
    expect(screen.getByLabelText(m.intake_name_label())).toBeDefined();
    expect(screen.queryByText(m.intake_reach_error())).toBeNull();
  });
});
