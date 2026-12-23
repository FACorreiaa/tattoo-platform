import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY, setLocale } from "@/features/i18n/locale.ts";
import { LocaleBoundary } from "@/features/i18n/LocaleBoundary.tsx";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Handler, SeenRequest } from "@/testing/stubApi.ts";
import { held, json, stubApi } from "@/testing/stubApi.ts";

import { IntakeRulesForm } from "./IntakeRulesForm.tsx";
import type { IntakeRules } from "./rulesQueries.ts";

// Another language remounts the page. What was saved before it is what the form starts from again: a save
// sends every rule, so an old one on the form would be put back at the studio.

const SAVE = "PUT /intake/rules";
const OLD: IntakeRules = {
  excludedStyleIds: [],
  excludedZones: [],
  acceptsCoverUps: true,
  minSessionCents: 6000,
  budgetOptionsCents: [],
  privacyText: "Texto antigo.",
};
const NEW: IntakeRules = { ...OLD, minSessionCents: 8000, privacyText: "Texto novo." };

function Section(): ReactElement {
  return (
    <LocaleBoundary>
      <IntakeRulesForm studioSlug="demo" />
    </LocaleBoundary>
  );
}

/** The form with the old rules, and the new ones typed on it. */
async function typeNewRules(answer: Handler): Promise<SeenRequest[]> {
  const seen = stubApi({
    "GET /intake/rules": json(200, OLD),
    "GET /style-groups": json(200, { items: [], ungrouped: [] }),
    [SAVE]: answer,
  });
  renderRoutes({ "/app/studio": Section }, "/app/studio");
  fireEvent.change(await screen.findByLabelText(m.rules_minimum()), { target: { value: "80" } });
  fireEvent.change(screen.getByLabelText(m.rules_privacy()), { target: { value: "Texto novo." } });
  return seen;
}

function save(): void {
  fireEvent.click(screen.getByRole("button", { name: m.rules_save() }));
}

function speakEnglish(): void {
  act(() => {
    setLocale("en");
  });
}

function shown(): string[] {
  return [m.rules_minimum(), m.rules_privacy()].map(
    (label) => screen.getByLabelText<HTMLInputElement | HTMLTextAreaElement>(label).value,
  );
}

function sent(seen: SeenRequest[]): unknown[] {
  return seen.filter(({ key }) => key === SAVE).map(({ body }) => body);
}

describe("the rules after a change of language", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("are the ones that were saved, on the form and in the next save", async () => {
    expect.assertions(2);

    const seen = await typeNewRules(json(200, NEW));
    save();
    await screen.findByText(m.rules_saved());
    speakEnglish();

    expect(shown()).toStrictEqual(["80", "Texto novo."]);

    save();
    await screen.findByText(m.rules_saved());

    expect(sent(seen)).toStrictEqual([NEW, NEW]);
  });

  it("are the ones that were saved when the answer comes after the change", async () => {
    expect.assertions(1);

    const answer = held();
    await typeNewRules(answer.handler);
    save();
    speakEnglish();
    answer.release(Response.json(NEW));

    await screen.findByDisplayValue("Texto novo.");

    expect(shown()).toStrictEqual(["80", "Texto novo."]);
  });
});
