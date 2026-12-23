import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";

import type { AnswersPatch } from "./answers.ts";
import { answered } from "./answersFixture.ts";
import type { SubmitIntake } from "./intakeApi.ts";
import { refusalOf, submissionOf } from "./submission.ts";

const MINIMUM = 6000;
const STYLES = [{ id: "fineline", name: "Fineline" }];
const COMPLETE: SubmitIntake = {
  source: "instagram",
  firstTattoo: false,
  coverUp: false,
  idea: "Uma andorinha em voo.",
  placement: { view: "front", zone: "forearm", side: "left" },
  widthCm: 12.5,
  heightCm: 6,
  referenceMediaIds: ["m1"],
  budgetMaxCents: MINIMUM,
  budgetAcknowledged: true,
  asKnownClient: false,
  name: "Ana Silva",
  phone: "+351 912 345 678",
  preferredDays: [],
  locale: "es",
  mode: "form",
};

function sent(patch: AnswersPatch, known = false): SubmitIntake | undefined {
  const answers = { ...answered(MINIMUM), ...patch };
  return submissionOf(answers, { references: ["m1"], known, styles: STYLES, minSessionCents: MINIMUM });
}

/** `COMPLETE` without `left`, and with `more`. */
function complete(left: readonly (keyof SubmitIntake)[], more: Partial<SubmitIntake> = {}): Record<string, unknown> {
  const kept = Object.entries(COMPLETE).filter(([field]) => !left.some((name) => name === field));
  return { ...Object.fromEntries(kept), ...more };
}

describe(submissionOf, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "es");
  });

  afterEach(() => {
    localStorage.clear();
  });

  it("sends each answer, in the page's language", () => {
    expect(sent({})).toStrictEqual(COMPLETE);
  });

  it("leaves out what was not answered", () => {
    expect(sent({ firstTattoo: "", heightCm: " ", budget: "unsure", phone: " ", instagram: "@ana" })).toStrictEqual(
      complete(["firstTattoo", "heightCm", "budgetMaxCents", "phone"], { instagram: "@ana" }),
    );
  });

  it("sends the style the visitor said yes to, not the one they were looking at", () => {
    expect(sent({ styleId: "fineline", stylePick: "" })).toMatchObject({ styleId: "fineline" });
    expect(sent({ stylePick: "fineline" })).not.toHaveProperty("styleId");
  });

  it("sends no style to a studio that offers none any more", () => {
    const answers = { ...answered(MINIMUM), styleId: "fineline" };

    expect(
      submissionOf(answers, { references: [], known: false, styles: [], minSessionCents: MINIMUM }),
    ).not.toHaveProperty("styleId");
  });

  it("names who recommended the studio only for a recommendation", () => {
    expect(sent({ source: "referral", referrerName: " Rui " })).toMatchObject({ referrerName: "Rui" });
    expect(sent({ source: "event", referrerName: "Rui" })).not.toHaveProperty("referrerName");
  });

  it("sends a known client with no contact details, whatever was typed before", () => {
    expect(
      sent({ email: "ana@example.test", preferredDays: ["sat"], availabilityNote: " Só à tarde " }, true),
    ).toStrictEqual(
      complete(["name", "phone"], { asKnownClient: true, preferredDays: ["sat"], availabilityNote: "Só à tarde" }),
    );
  });

  it("acknowledges only the minimum the visitor confirmed", () => {
    expect(sent({ minimumSeen: 5000 })).toMatchObject({ budgetAcknowledged: false });
    expect(submissionOf(answered(0), { references: [], known: false, styles: [], minSessionCents: 0 })).toMatchObject({
      budgetAcknowledged: false,
      budgetMaxCents: 10_000,
    });
  });
});

describe(refusalOf, () => {
  it.each([
    ["invalid_style", "style", "stylePick"],
    ["invalid_idea", "idea", "idea"],
    ["invalid_placement", "placement", "zone"],
    ["invalid_size", "size", "widthCm"],
    ["invalid_budget", "size", "budget"],
    ["declined_below_minimum", "size", "budget"],
    ["minimum_not_acknowledged", "size", "minimumSeen"],
    ["invalid_name", "contact", "name"],
    ["invalid_phone", "contact", "phone"],
    ["invalid_instagram", "contact", "instagram"],
    ["invalid_email", "contact", "email"],
    ["contact_required", "contact", "phone"],
  ])("sends %s to the %s step, on its field", (code, screen, field) => {
    const refusal = refusalOf(code, MINIMUM);

    expect(refusal.screen).toBe(screen);
    expect(Object.keys(refusal.errors)).toStrictEqual([field]);
    expect(refusal.note).toBeUndefined();
  });

  it.each([
    ["too_many_intakes", (): string => m.intake_error_too_many()],
    ["too_many_sessions", (): string => m.intake_error_too_many()],
    ["invalid_request", (): string => m.intake_error_request()],
    ["failed", (): string => m.intake_error_failed()],
    ["internal", (): string => m.intake_error_failed()],
  ])("says %s on the summary, about no single answer", (code, text) => {
    expect(refusalOf(code, MINIMUM)).toStrictEqual({ screen: "summary", errors: {}, note: text() });
  });
});
