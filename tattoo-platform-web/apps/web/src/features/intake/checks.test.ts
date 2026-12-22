import { describe, expect, it } from "vite-plus/test";

import type { AnswersPatch } from "./answers.ts";
import { answered } from "./answersFixture.ts";
import { budgetOf, problemsOf } from "./checks.ts";
import type { StepId } from "./steps.ts";
import { stepsFor } from "./steps.ts";

const MINIMUM = 6000;

/** The answers of `step` that stop it, with a complete intake but for `patch`. */
function stopped(step: StepId, patch: AnswersPatch, known = false): string[] {
  return Object.keys(problemsOf(step, { ...answered(MINIMUM), ...patch }, { minSessionCents: MINIMUM, known }));
}

describe(problemsOf, () => {
  it("lets a complete intake through every step", () => {
    expect(stepsFor(true).flatMap((step) => stopped(step, {}))).toStrictEqual([]);
  });

  it.each<[string, StepId, AnswersPatch, string[]]>([
    ["no source", "idea", { source: "" }, ["source"]],
    ["no answer about a cover-up", "idea", { coverUp: "" }, ["coverUp"]],
    ["an idea of spaces", "idea", { idea: " \n " }, ["idea"]],
    ["an idea of 1001 characters", "idea", { idea: "a".repeat(1001) }, ["idea"]],
    ["an idea with a tab", "idea", { idea: "a\tb" }, ["idea"]],
    ["a referrer of 81 characters", "idea", { source: "referral", referrerName: "a".repeat(81) }, ["referrerName"]],
    ["no view, zone or side", "placement", { view: "", zone: "", side: "" }, ["view", "zone", "side"]],
    ["a zone the view does not show", "placement", { view: "front", zone: "calf" }, ["zone"]],
    ["a width of 0", "size", { widthCm: "0" }, ["widthCm"]],
    ["a height of 201", "size", { heightCm: "201" }, ["heightCm"]],
    ["no budget", "size", { budget: "" }, ["budget"]],
    ["a chip under the minimum of now", "size", { budget: "5000" }, ["budget"]],
    ["no amount after “Mais”", "size", { budget: "more", budgetEuros: "" }, ["budgetEuros"]],
    ["an amount under the minimum", "size", { budget: "more", budgetEuros: "59" }, ["budgetEuros"]],
    ["a minimum not confirmed", "size", { minimumSeen: 0 }, ["minimumSeen"]],
    ["another minimum confirmed", "size", { minimumSeen: 5000 }, ["minimumSeen"]],
    ["no name", "contact", { name: " " }, ["name"]],
    ["a name of 81 characters", "contact", { name: "a".repeat(81) }, ["name"]],
    ["neither phone nor Instagram", "contact", { phone: "", instagram: "" }, ["phone"]],
    ["a phone without its country", "contact", { phone: "912345678" }, ["phone"]],
    ["something that is no handle", "contact", { instagram: "ana tattoo" }, ["instagram"]],
    ["half an email", "contact", { email: "ana@" }, ["email"]],
    ["a note of 201 characters", "contact", { availabilityNote: "a".repeat(201) }, ["availabilityNote"]],
  ])("stops at %s", (...[, step, patch, fields]) => {
    expect(stopped(step, patch)).toStrictEqual(fields);
  });

  it.each<[string, StepId, AnswersPatch]>([
    // The API counts runes: an emoji is one, and so is a line break however the browser writes it.
    ["an idea of 1000 emoji", "idea", { idea: "🌹".repeat(1000) }],
    ["an idea of 1000 characters with a CRLF among them", "idea", { idea: `${"a".repeat(998)}\r\nb` }],
    ["a referrer left over from another source", "idea", { source: "event", referrerName: "a".repeat(81) }],
    ["no first tattoo answer", "idea", { firstTattoo: "" }],
    ["no height", "size", { heightCm: "" }],
    ["a decimal comma", "size", { widthCm: "12,5", heightCm: "6.0" }],
    ["a budget not known yet", "size", { budget: "unsure" }],
    ["a chip the studio no longer offers", "size", { budget: "8000" }],
    ["an amount at the minimum", "size", { budget: "more", budgetEuros: "60" }],
    ["Instagram only", "contact", { phone: "", instagram: "@ana.tattoo" }],
    ["no email, days or note", "contact", { email: "", preferredDays: [], availabilityNote: "" }],
  ])("takes %s", (_name, step, patch) => {
    expect(stopped(step, patch)).toStrictEqual([]);
  });

  it("asks a known visitor for no contact, and still reads the note", () => {
    const nothing = { name: "", phone: "", instagram: "", email: "nonsense" };

    expect(stopped("contact", nothing, true)).toStrictEqual([]);
    expect(stopped("contact", { ...nothing, availabilityNote: "a".repeat(201) }, true)).toStrictEqual([
      "availabilityNote",
    ]);
  });

  it("asks for no confirmation when the studio has no minimum", () => {
    const answers = { ...answered(0), minimumSeen: 0, budget: "10000" };

    expect(problemsOf("size", answers, { minSessionCents: 0, known: false })).toStrictEqual({});
  });
});

describe(budgetOf, () => {
  it.each([
    [{ budget: "12000", budgetEuros: "999" }, 12_000],
    [{ budget: "8050", budgetEuros: "" }, 8050],
    [{ budget: "5999", budgetEuros: "999" }, undefined],
    [{ budget: "unsure", budgetEuros: "999" }, "unsure"],
    [{ budget: "more", budgetEuros: "1.500" }, 150_000],
    [{ budget: "more", budgetEuros: "10" }, undefined],
    [{ budget: "", budgetEuros: "" }, undefined],
  ])("reads %j as %j", (answers, budget) => {
    expect(budgetOf(answers, MINIMUM)).toBe(budget);
  });
});
