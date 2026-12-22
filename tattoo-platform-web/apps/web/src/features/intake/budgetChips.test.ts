import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";

import type { PublicIntake } from "./decline.ts";
import { readDraft } from "./draftStorage.ts";
import {
  bodies,
  choose,
  INTAKE,
  keepDraft,
  next,
  on,
  press,
  refuse,
  rules,
  settle,
  SUBMIT,
  visit,
} from "./intakeHarness.ts";

const OWN = [8000, 15_000, 30_000, 60_000];
const ALWAYS = ["Mais", "Ainda não sei"];

function words(list: readonly Element[]): string[] {
  return list.map(({ textContent }) => textContent.replaceAll(/\s/gu, " "));
}

/** The budget chips: their words, and the chosen one's. */
function chips(): { all: string[]; chosen: string[] } {
  const group = screen.getByRole("radiogroup", { name: m.intake_budget_label() });
  const all = [...group.querySelectorAll("[role=radio]")];
  return { all: words(all), chosen: words(all.filter((chip) => chip.getAttribute("aria-checked") === "true")) };
}

async function openSize(patch: Partial<PublicIntake>): Promise<void> {
  visit({ [INTAKE]: rules(patch) }, "#size");
  await on(m.intake_step_size());
}

describe("the budget chips", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it.each<[string, Partial<PublicIntake>, string[]]>([
    ["the studio's own amounts", { budgetOptionsCents: OWN }, ["Até 80 €", "Até 150 €", "Até 300 €", "Até 600 €"]],
    ["its minimum once, twice and four times", {}, ["Até 60 €", "Até 120 €", "Até 240 €"]],
    ["100, 200 and 400 € with no minimum", { minSessionCents: 0 }, ["Até 100 €", "Até 200 €", "Até 400 €"]],
  ])("are %s, then «Mais» and «Ainda não sei»", async (_name, patch, amounts) => {
    expect.assertions(1);

    keepDraft({ budget: "" });
    await openSize(patch);

    expect(chips()).toStrictEqual({ all: [...amounts, ...ALWAYS], chosen: [] });
  });

  it("keep showing an amount the studio no longer offers, in its place, until another is chosen", async () => {
    expect.assertions(4);

    keepDraft({ budget: "12000" });
    await openSize({ budgetOptionsCents: OWN });

    expect(chips()).toStrictEqual({
      all: ["Até 80 €", "Até 120 €", "Até 150 €", "Até 300 €", "Até 600 €", ...ALWAYS],
      chosen: ["Até 120 €"],
    });
    expect(readDraft("demo").budget).toBe("12000");

    choose(m.intake_budget_label(), m.intake_budget_unsure());

    expect(chips()).toStrictEqual({
      all: ["Até 80 €", "Até 150 €", "Até 300 €", "Até 600 €", ...ALWAYS],
      chosen: ["Ainda não sei"],
    });
    expect(readDraft("demo").budget).toBe("unsure");
  });

  it("send an amount the studio no longer offers as the visitor chose it", async () => {
    expect.assertions(1);

    keepDraft({ budget: "7000" });
    const seen = visit({ [INTAKE]: rules({ budgetOptionsCents: OWN }) }, "#summary");
    await on(m.intake_step_summary());
    press(m.intake_submit());
    await settle();

    expect(bodies(seen, SUBMIT)).toMatchObject([{ budgetMaxCents: 7000 }]);
  });

  it("say why an amount kept from before is under the minimum of now", async () => {
    expect.assertions(2);

    keepDraft({ budget: "5000" });
    await openSize({ budgetOptionsCents: OWN });
    next();
    await settle();

    expect(chips().chosen).toStrictEqual(["Até 50 €"]);
    expect(screen.getByText(/^O estúdio não faz sessões abaixo de 60/u)).toBeDefined();
  });

  it("follow the amounts the studio set meanwhile, once a refusal asks for its rules again", async () => {
    expect.assertions(1);

    keepDraft({ budget: "8000" });
    let now: Partial<PublicIntake> = { budgetOptionsCents: OWN };
    visit(
      {
        [INTAKE]: (request) => rules(now)(request),
        [SUBMIT]: (request) => {
          now = { minSessionCents: 9000, budgetOptionsCents: [9000, 20_000] };
          return refuse(422, "declined_below_minimum")(request);
        },
      },
      "#summary",
    );
    await on(m.intake_step_summary());
    press(m.intake_submit());
    await settle();
    await on(m.intake_step_size());

    expect(chips()).toStrictEqual({ all: ["Até 80 €", "Até 90 €", "Até 200 €", ...ALWAYS], chosen: ["Até 80 €"] });
  });
});
