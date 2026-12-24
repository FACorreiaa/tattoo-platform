import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { answered } from "./answersFixture.ts";
import type { keepSent, SentIntake, sentIn } from "./sentIntakes.ts";

const VISIT = "visit-1";
const SENT: SentIntake = {
  already: false,
  replyDays: 2,
  shown: { answers: answered(0), references: [], client: { known: true, firstName: "Marta", consent: "granted" } },
};

/** The module as a page that was just loaded has it. */
function afterReload(): Promise<{ keepSent: typeof keepSent; sentIn: typeof sentIn }> {
  vi.resetModules();
  return import("./sentIntakes.ts");
}

describe("what was sent, after a reload", () => {
  afterEach(() => {
    sessionStorage.clear();
    vi.restoreAllMocks();
  });

  it("is still known to be sent, without what the visitor wrote", async () => {
    expect.assertions(3);

    const { keepSent } = await afterReload();
    keepSent(VISIT, SENT);
    const { sentIn } = await afterReload();

    expect(sentIn(VISIT)).toStrictEqual({ already: false, replyDays: 2 });
    expect(sessionStorage).toHaveLength(1);
    expect(sessionStorage.getItem(`tp-intake-sent:${VISIT}`)).toBe('{"already":false,"replyDays":2}');
  });

  it("still says that it had arrived before, and what did not go with it", async () => {
    expect.assertions(1);

    const { keepSent } = await afterReload();
    keepSent(VISIT, { already: true, missed: 1, replyDays: undefined });
    const { sentIn } = await afterReload();

    expect(sentIn(VISIT)).toStrictEqual({ already: true, missed: 1, replyDays: undefined });
  });

  it("is nothing in another visit", async () => {
    expect.assertions(1);

    const { keepSent } = await afterReload();
    keepSent(VISIT, SENT);
    const { sentIn } = await afterReload();

    expect(sentIn("visit-2")).toBeUndefined();
  });

  it.each(["{", "7", "null", "{}", '{"already":"yes"}'])("is nothing when the browser holds %s", async (text) => {
    expect.assertions(1);

    sessionStorage.setItem(`tp-intake-sent:${VISIT}`, text);
    const { sentIn } = await afterReload();

    expect(sentIn(VISIT)).toBeUndefined();
  });

  it("is known until the page is left in a browser that refuses storage", async () => {
    expect.assertions(1);

    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("refused");
    });
    const { keepSent, sentIn } = await afterReload();
    keepSent(VISIT, SENT);

    expect(sentIn(VISIT)).toBe(SENT);
  });
});
