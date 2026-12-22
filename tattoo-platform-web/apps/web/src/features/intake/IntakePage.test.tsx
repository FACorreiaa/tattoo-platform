import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";

import { readDraft } from "./draftStorage.ts";
import {
  bodies,
  choose,
  INTAKE,
  keepDraft,
  KNOWN,
  next,
  on,
  press,
  refuse,
  rules,
  SESSIONS,
  settle,
  STUDIO_NAME,
  SUBMIT,
  type,
  visit,
  VISITOR,
} from "./intakeHarness.ts";
import { IntakePage } from "./IntakePage.tsx";

/** What the control `label` says is wrong with it. */
function problemOf(label: string): string | null | undefined {
  const control = screen.getByLabelText(label);
  return document.querySelector(`[id="${control.getAttribute("aria-describedby")}"]`)?.textContent;
}

describe(IntakePage, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("says there is no such studio, or that it could not be opened, with a way to try again", async () => {
    expect.assertions(3);

    visit({ [INTAKE]: refuse(404, "studio_not_found") });

    await expect(on(m.studio_not_found_title())).resolves.toBeDefined();

    cleanup();
    visit({ [INTAKE]: refuse(500, "internal") });

    await expect(on(m.intake_failed_title())).resolves.toBeDefined();
    expect(screen.getByRole("button", { name: m.common_retry() })).toBeDefined();
  });

  it("goes from the first question to the confirmation, and sends what was answered", async () => {
    expect.assertions(5);

    const seen = visit();
    await on(m.intake_step_idea());
    choose(m.intake_source_label(), m.intake_source_instagram());
    choose(m.intake_cover_label(), m.intake_no());
    type(m.intake_idea_label(), "Uma andorinha.\nNo pulso.");
    next();
    await on(m.intake_step_placement());
    choose(m.intake_view_label(), m.intake_view_front());
    type(m.intake_zone_label(), "forearm");
    choose(m.intake_side_label(), m.intake_side_left());
    next();
    await on(m.intake_step_size());
    type(m.intake_width_label(), "12,5");
    screen.getByRole("checkbox").click();
    choose(m.intake_budget_label(), m.intake_budget_unsure());
    next();
    await on(m.intake_step_contact());

    expect(screen.getByText(m.intake_contact_notice({ studio: STUDIO_NAME }))).toBeDefined();

    type(m.intake_name_label(), "Ana Silva");
    type(m.intake_phone_label(), "+351 912 345 678");
    next();
    await on(m.intake_step_summary());
    press(m.intake_submit());
    await on(m.intake_sent_title());

    expect(screen.getByText(m.intake_sent_reply_other({ days: "2" }))).toBeDefined();
    expect(readDraft("demo").idea).toBe("");
    expect(bodies(seen, SESSIONS)).toHaveLength(1);
    expect(bodies(seen, SUBMIT)).toStrictEqual([
      {
        source: "instagram",
        coverUp: false,
        idea: "Uma andorinha.\nNo pulso.",
        placement: { view: "front", zone: "forearm", side: "left" },
        widthCm: 12.5,
        referenceMediaIds: [],
        budgetAcknowledged: true,
        asKnownClient: false,
        name: "Ana Silva",
        phone: "+351 912 345 678",
        preferredDays: [],
        locale: "pt-PT",
        mode: "form",
      },
    ]);
  });

  it("stops at a step with something missing, says it on the field, and goes to the first one", async () => {
    expect.assertions(4);

    visit();
    await on(m.intake_step_idea());
    type(m.intake_idea_label(), " ");
    next();
    await settle();

    expect(problemOf(m.intake_idea_label())).toBe(m.intake_idea_error());
    expect(screen.getByRole("radiogroup", { name: m.intake_source_label() }).getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement?.textContent).toBe(m.intake_source_instagram());

    type(m.intake_idea_label(), "Uma rosa");

    expect(screen.queryByText(m.intake_idea_error())).toBeNull();
  });

  it("moves focus to the next step's heading, which says how far along it is", async () => {
    expect.assertions(2);

    keepDraft();
    visit();
    await on(m.intake_step_idea());
    next();
    const heading = await on(m.intake_step_placement());
    await settle();

    expect(document.activeElement).toBe(heading);
    expect(heading.textContent).toBe(`${m.intake_progress({ step: "2", total: "4" })}: ${m.intake_step_placement()}`);
  });

  it("opens an earlier visit at its step with its answers, and no step ahead of an unanswered one", async () => {
    expect.assertions(3);

    keepDraft();
    visit({}, "#size");
    await on(m.intake_step_size());

    expect(screen.getByLabelText<HTMLInputElement>(m.intake_width_label()).value).toBe("12,5");

    cleanup();
    keepDraft({ zone: "" });
    visit({}, "#summary");

    await expect(on(m.intake_step_placement())).resolves.toBeDefined();
    expect(screen.queryByRole("button", { name: m.intake_submit() })).toBeNull();
  });

  it("says no politely to a zone the studio does not tattoo, with the way back and a way to change it", async () => {
    expect.assertions(5);

    keepDraft({ zone: "fingers" });
    visit({}, "#placement");
    await on(m.intake_step_placement());
    const reason = m.intake_declined_placement({ zone: m.intake_zone_fingers() });

    expect(problemOf(m.intake_zone_label())).toBe(reason);

    next();

    await expect(on(m.intake_declined_title({ studio: STUDIO_NAME }))).resolves.toBeDefined();
    expect(screen.getByText(reason)).toBeDefined();
    expect(screen.getByRole("link", { name: m.post_back({ studio: STUDIO_NAME }) }).getAttribute("href")).toBe("/demo");

    press(m.intake_declined_change());

    await expect(on(m.intake_step_placement())).resolves.toBeDefined();
  });

  it("says no to a cover-up before asking for the rest", async () => {
    expect.assertions(2);

    visit();
    await on(m.intake_step_idea());
    choose(m.intake_cover_label(), m.intake_yes());

    expect(screen.getByText(m.intake_declined_cover_up())).toBeDefined();

    next();

    await expect(on(m.intake_declined_title({ studio: STUDIO_NAME }))).resolves.toBeDefined();
  });

  it("forgets a zone the new view does not show", async () => {
    expect.assertions(2);

    keepDraft({ view: "back", zone: "calf" });
    visit({}, "#placement");
    await on(m.intake_step_placement());
    choose(m.intake_view_label(), m.intake_view_left());

    expect(screen.getByLabelText<HTMLSelectElement>(m.intake_zone_label()).value).toBe("calf");

    choose(m.intake_view_label(), m.intake_view_front());

    expect(screen.getByLabelText<HTMLSelectElement>(m.intake_zone_label()).value).toBe("");
  });

  it("goes back to the summary after an answer was edited from it", async () => {
    expect.assertions(2);

    keepDraft();
    visit({}, "#summary");
    await on(m.intake_step_summary());
    press(m.intake_edit_step({ step: m.intake_step_idea() }));
    await on(m.intake_step_idea());
    type(m.intake_idea_label(), "Uma rosa");
    next();

    await expect(on(m.intake_step_summary())).resolves.toBeDefined();
    expect(screen.getByText("Uma rosa")).toBeDefined();
  });

  it("greets a known visitor, asks for no contact details, and sends the lead as theirs", async () => {
    expect.assertions(4);

    keepDraft({ name: "", phone: "" });
    const seen = visit({ [VISITOR]: KNOWN }, "#contact");
    await on(m.intake_known_hello({ name: "Ana" }));

    expect(screen.getByText(m.intake_contact_notice({ studio: STUDIO_NAME }))).toBeDefined();
    expect(screen.queryByLabelText(m.intake_name_label())).toBeNull();
    expect(screen.queryByLabelText(m.intake_phone_label())).toBeNull();

    next();
    await on(m.intake_step_summary());
    press(m.intake_submit());
    await on(m.intake_sent_title());

    expect(bodies(seen, SUBMIT)).toMatchObject([{ asKnownClient: true }]);
  });

  it("asks someone else on a personal link for their own contact, and sends the lead as nobody's", async () => {
    expect.assertions(3);

    keepDraft();
    const seen = visit({ [VISITOR]: KNOWN }, "#contact");
    await on(m.intake_known_hello({ name: "Ana" }));
    press(m.intake_known_not_me({ name: "Ana" }));
    const heading = await on(m.intake_step_contact());
    await settle();

    expect(document.activeElement).toBe(heading);
    expect(screen.getByLabelText(m.intake_name_label())).toBeDefined();

    next();
    await on(m.intake_step_summary());
    press(m.intake_submit());
    await on(m.intake_sent_title());

    expect(bodies(seen, SUBMIT)).toMatchObject([{ asKnownClient: false, name: "Ana Silva" }]);
  });

  it("asks for no minimum when the studio has none", async () => {
    expect.assertions(2);

    keepDraft({ minimumSeen: 0, budget: "" });
    visit({ [INTAKE]: rules({ minSessionCents: 0 }) }, "#size");
    await on(m.intake_step_size());

    expect(screen.queryByRole("checkbox")).toBeNull();
    expect(
      screen
        .getByRole("radiogroup", { name: m.intake_budget_label() })
        .textContent?.replaceAll(/\s/gu, " ")
        .startsWith("Até 100 €Até 200 €Até 400 €"),
    ).toBe(true);
  });
});
