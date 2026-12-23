import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import type { Handler } from "@/testing/stubApi.ts";
import { held, json, offline, onceThen } from "@/testing/stubApi.ts";

import { EMPTY_DRAFT, readDraft } from "./draftStorage.ts";
import { keepDraft, on, press, refuse, settle, STUDIO_NAME, SUBMIT, visit } from "./intakeHarness.ts";

// A lead ends its session as it is stored, so a session gone before its time says that the submit nobody
// answered did arrive.

const HOUR_MS = 3_600_000;
const GONE = refuse(401, "intake_session_invalid");

/** The session's end, `hours` from now (or ago) for the browser's own clock. */
function inHours(hours: number): string {
  return new Date(Date.now() + hours * HOUR_MS).toISOString();
}

/** Opens the summary of the draft in the browser. */
async function open(submit: Handler): Promise<void> {
  visit({ [SUBMIT]: submit }, "#summary");
  await on(m.intake_step_summary());
}

async function send(): Promise<void> {
  press(m.intake_submit());
  await settle();
}

function alreadyThere(): HTMLElement | null {
  return screen.queryByText(m.intake_sent_already({ studio: STUDIO_NAME }));
}

describe("an intake whose answer was lost", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
    keepDraft({ token: "tok", expiresAt: inHours(48), references: ["m1"] });
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("is said to have arrived when the session is gone before its time, and is forgotten here", async () => {
    expect.assertions(5);

    await open(onceThen(offline, GONE));
    await send();

    expect(readDraft("demo").unanswered).toBe(true);

    await send();

    await expect(on(m.intake_sent_title())).resolves.toBeDefined();
    expect(alreadyThere()).not.toBeNull();
    expect(screen.getByText(m.intake_sent_reply_other({ days: "2" }))).toBeDefined();
    expect(readDraft("demo")).toStrictEqual(EMPTY_DRAFT);
  });

  // The lead may be stored: whoever answered is not the studio's server, and does not know.
  it.each([
    ["a proxy's own page", (): Response => new Response("<html>502 Bad Gateway</html>", { status: 502 })],
    ["nothing in it", (): Response => new Response(undefined, { status: 504 })],
    ["JSON that is not the API's", json(503, { message: "no healthy upstream" })],
  ])("is recognised after a server error with %s", async (_name, first) => {
    expect.assertions(4);

    await open(onceThen(first, GONE));
    await send();

    expect(screen.getByRole("alert").textContent).toBe(m.intake_error_failed());
    expect(readDraft("demo").unanswered).toBe(true);

    await send();

    expect(alreadyThere()).not.toBeNull();
    expect(readDraft("demo")).toStrictEqual(EMPTY_DRAFT);
  });

  it("is still recognised with a little over a day left", async () => {
    expect.assertions(1);

    keepDraft({ token: "tok", expiresAt: inHours(25) });
    await open(onceThen(offline, GONE));
    await send();
    await send();

    expect(alreadyThere()).not.toBeNull();
  });

  it("does not list answers that may have changed since it arrived", async () => {
    expect.assertions(1);

    await open(onceThen(offline, GONE));
    await send();
    await send();
    await on(m.intake_sent_title());

    expect(screen.queryByText("Uma andorinha em voo.")).toBeNull();
  });

  it.each([
    ["was not answered", offline],
    ["was still on its way", held().handler],
  ])("is recognised after a reload when it %s", async (_name, first) => {
    expect.assertions(2);

    await open(first);
    await send();
    cleanup();
    await open(GONE);
    await send();

    expect(alreadyThere()).not.toBeNull();
    expect(readDraft("demo")).toStrictEqual(EMPTY_DRAFT);
  });

  // The phone's clock can be slow: a session about to end by it may have ended already.
  it.each([
    ["had reached its end", -1],
    ["may have, by a clock a day slow", 23],
  ])("starts over when the session %s: it may not have arrived", async (_name, hours) => {
    expect.assertions(3);

    keepDraft({ token: "tok", expiresAt: inHours(hours) });
    await open(onceThen(offline, GONE));
    await send();
    await send();

    expect(alreadyThere()).toBeNull();
    expect(screen.getByRole("alert").textContent).toBe(m.intake_error_session());
    expect(readDraft("demo").idea).toBe("Uma andorinha em voo.");
  });

  it.each([
    ["a server error", refuse(500, "internal")],
    ["a refusal", refuse(422, "invalid_request")],
  ])("starts over when the submit before was answered, with %s", async (_name, first) => {
    expect.assertions(3);

    keepDraft({ token: "tok", expiresAt: inHours(48) });
    await open(onceThen(first, GONE));
    await send();

    expect(readDraft("demo").unanswered).toBeUndefined();

    await send();

    expect(alreadyThere()).toBeNull();
    expect(screen.getByRole("alert").textContent).toBe(m.intake_error_session());
  });

  it("is recognised after the hour's limit stood in between: it says nothing about the first submit", async () => {
    expect.assertions(3);

    const limitThenGone = onceThen(refuse(429, "too_many_intakes"), GONE);
    await open(onceThen(offline, limitThenGone));
    await send();
    await send();

    expect(screen.getByRole("alert").textContent).toBe(m.intake_error_too_many());

    await send();

    expect(alreadyThere()).not.toBeNull();
    expect(readDraft("demo")).toStrictEqual(EMPTY_DRAFT);
  });

  // What the server, or a proxy before it, can answer without having looked at the session.
  it.each([
    ["the hour's limit", refuse(429, "too_many_intakes")],
    ["a server error", refuse(500, "internal")],
    ["a proxy's own page", json(502, "Bad gateway")],
    ["no such studio", refuse(404, "studio_not_found")],
  ])("stays marked as unanswered through %s", async (_name, answer) => {
    expect.assertions(1);

    keepDraft({ token: "tok", expiresAt: inHours(48), unanswered: true });
    await open(answer);
    await send();

    expect(readDraft("demo").unanswered).toBe(true);
  });

  it("is taken as not stored once the API answered about its session", async () => {
    expect.assertions(3);

    keepDraft({ token: "tok", expiresAt: inHours(48), unanswered: true });
    await open(onceThen(refuse(400, "invalid_request"), GONE));
    await send();

    expect(readDraft("demo").unanswered).toBeUndefined();

    await send();

    expect(alreadyThere()).toBeNull();
    expect(screen.getByRole("alert").textContent).toBe(m.intake_error_session());
  });

  it("is confirmed as any other when the next submit goes through", async () => {
    expect.assertions(3);

    await open(onceThen(offline, json(201, { replyDays: 2 })));
    await send();
    await send();
    await on(m.intake_sent_title());

    expect(alreadyThere()).toBeNull();
    expect(screen.getByText(m.intake_sent_body({ studio: STUDIO_NAME }))).toBeDefined();
    expect(screen.getByText("Uma andorinha em voo.")).toBeDefined();
  });
});
