import { parseDate } from "@internationalized/date";
import { describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { DRAFT } from "./pollFixtures.ts";
import { canAddAsClient, draftOf, formatClosesOn, isEditable, pollUrl, toInput, validateDraft } from "./pollQueries.ts";

const OPTION = { key: 1, label: "Rosas", styleId: "" };

function options(count: number): { key: number; label: string; styleId: string }[] {
  return Array.from({ length: count }, (_unused, index) => ({ key: index, label: `Opção ${index}`, styleId: "" }));
}

describe(validateDraft, () => {
  it("accepts a question and two to six options", () => {
    expect.assertions(3);

    expect(validateDraft({ question: "Qual?", options: options(2) })).toStrictEqual({});
    expect(validateDraft({ question: "Qual?", options: options(6) })).toStrictEqual({});
    expect(validateDraft({ question: "x".repeat(200), options: options(3) })).toStrictEqual({});
  });

  it("refuses an empty or too long question, counting characters after trimming", () => {
    expect.assertions(3);

    expect(validateDraft({ question: "   ", options: options(2) }).question).toBe(m.poll_error_question());
    expect(validateDraft({ question: "x".repeat(201), options: options(2) }).question).toBe(m.poll_error_question());
    // 200 emoji are 200 characters, however many bytes or UTF-16 units they take.
    expect(validateDraft({ question: "🌹".repeat(200), options: options(2) })).toStrictEqual({});
  });

  it("refuses fewer than two and more than six options", () => {
    expect.assertions(2);

    expect(validateDraft({ question: "Qual?", options: options(1) }).options).toBe(m.poll_error_options_count());
    expect(validateDraft({ question: "Qual?", options: options(7) }).options).toBe(m.poll_error_options_count());
  });

  it("refuses an empty or over-80-character option, and says which", () => {
    expect.assertions(2);

    const blank = [OPTION, { key: 2, label: "  ", styleId: "" }];
    const long = [OPTION, { key: 2, label: "y".repeat(81), styleId: "" }];

    expect(validateDraft({ question: "Qual?", options: blank }).labels).toStrictEqual({
      2: m.poll_error_option_label(),
    });
    expect(validateDraft({ question: "Qual?", options: long }).labels).toStrictEqual({
      2: m.poll_error_option_label(),
    });
  });
});

describe(toInput, () => {
  it("trims, leaves out an unset style, and sends the last day", () => {
    expect.assertions(1);

    const input = toInput({
      question: "  Qual?  ",
      options: [
        { key: 1, label: " Rosas ", styleId: "s1" },
        { key: 2, label: "Cobras", styleId: "" },
      ],
      closesOn: parseDate("2026-12-30"),
    });

    expect(input).toStrictEqual({
      question: "Qual?",
      options: [{ label: "Rosas", styleId: "s1" }, { label: "Cobras" }],
      closesOn: "2026-12-30",
    });
  });

  it("leaves the last day out when there is none, which clears it", () => {
    expect.assertions(2);

    expect(toInput(draftOf(DRAFT))).not.toHaveProperty("closesOn");
    expect(toInput(draftOf({ ...DRAFT, closesOn: "2026-12-30" }))).toHaveProperty("closesOn", "2026-12-30");
  });
});

describe(formatClosesOn, () => {
  it("names the day itself, whatever the viewer's time zone", () => {
    expect.assertions(1);

    expect(formatClosesOn("2027-01-03")).toBe("3 de janeiro de 2027");
  });
});

describe(pollUrl, () => {
  it("is the public poll page of the studio, under the site's own origin", () => {
    expect.assertions(1);

    expect(pollUrl("https://tattoo.test", "demo", "abc")).toBe("https://tattoo.test/demo/poll/abc");
  });
});

describe(canAddAsClient, () => {
  it("offers it to a voter who gave a handle and is not yet a client", () => {
    expect.assertions(3);

    expect(canAddAsClient({ name: "Ana", handle: "ana", optionId: "o" })).toBe(true);
    expect(canAddAsClient({ name: "Rui", handle: "rui", clientId: "c", optionId: "o" })).toBe(false);
    expect(canAddAsClient({ name: "Sem", optionId: "o" })).toBe(false);
  });
});

describe(isEditable, () => {
  it("is true for a draft only", () => {
    expect.assertions(3);

    expect(isEditable({ state: "draft" })).toBe(true);
    expect(isEditable({ state: "open" })).toBe(false);
    expect(isEditable({ state: "closed" })).toBe(false);
  });
});
