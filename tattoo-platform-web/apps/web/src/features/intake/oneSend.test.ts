import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import type { Handler, Routes, SeenRequest } from "@/testing/stubApi.ts";
import { gated, json, offline, onceThen } from "@/testing/stubApi.ts";

import {
  bodies,
  INTAKE,
  keepDraft,
  on,
  PATH,
  press,
  refuse,
  rules,
  SESSIONS,
  settle,
  speak,
  STUDIO,
  STUDIO_NAME,
  SUBMIT,
  visit,
  visitFromStudio,
} from "./intakeHarness.ts";
import { goToSummary } from "./intakeSteps.ts";
import { image, stubPreviews, UPLOADS } from "./uploadsHarness.ts";

// A change of language puts another form on the page while the first one's requests are on their way. A second
// submit then is a second lead at the studio.

const HOUR_MS = 3_600_000;
const CREATED = 201;

/** A session of its own for each start: "t1", "t2"… */
function sessions(): Handler {
  let count = 0;
  return () => {
    count += 1;
    const expiresAt = new Date(Date.now() + 48 * HOUR_MS).toISOString();
    return Response.json({ token: `t${count}`, expiresAt }, { status: CREATED });
  };
}

const taken = json(CREATED, { replyDays: 2 });

/** `answer`, keeping the session each request came with in `tokens`. */
function noting(tokens: (string | null)[], answer: Handler): Handler {
  return (request) => {
    tokens.push(request.headers.get("X-Tp-Intake"));
    return answer(request);
  };
}

function send(): HTMLElement {
  return screen.getByRole("button", { name: m.intake_submit() });
}

/** "Enviar" while a send is on its way: a pending button keeps the focus, so it is not `disabled`. */
function isHeld(): boolean {
  return send().getAttribute("aria-disabled") === "true";
}

/** No answer, as `fetch` leaves it, until the request's own signal gives up. */
function never(request: Request): Promise<Response> {
  // oxlint-disable-next-line promise/avoid-new -- the one way to wait for the signal
  return new Promise((_resolve, reject) => {
    request.signal.addEventListener("abort", () => {
      reject(new DOMException("x", "TimeoutError"));
    });
  });
}

async function addImage(): Promise<void> {
  fireEvent.change(screen.getByLabelText(m.intake_refs_add()), { target: { files: [image()] } });
  await settle();
}

/** Presses "Enviar" on the summary and changes the language before anything is answered. */
async function sendAndSpeak(routes: Routes): Promise<SeenRequest[]> {
  const seen = visit(routes, "#summary");
  await on(m.intake_step_summary());
  press(m.intake_submit());
  await settle();
  await speak("en");
  await on(m.intake_step_summary());
  return seen;
}

describe("one send at a time", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
    stubPreviews();
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it.each([
    ["session", SESSIONS, sessions()],
    ["submit", SUBMIT, taken],
  ])("sends once when the language changes during the %s", async (_name, route, answer) => {
    expect.assertions(4);

    const { handler, open } = gated(answer);
    keepDraft();
    const seen = await sendAndSpeak({ [SESSIONS]: sessions(), [SUBMIT]: taken, [route]: handler });

    const back = screen.getByRole<HTMLButtonElement>("button", { name: m.intake_back() });
    const areHeld = [isHeld(), back.disabled];
    // The button is off; Enter in the form asks all the same.
    fireEvent.submit(send());
    await settle();
    open();
    await settle();

    await expect(on(m.intake_sent_title())).resolves.toBeDefined();
    expect(bodies(seen, SESSIONS)).toHaveLength(1);
    expect(bodies(seen, SUBMIT)).toHaveLength(1);
    expect(areHeld).toStrictEqual([true, true]);
  });

  it("finds out on the next try that a request whose answer was lost had arrived", async () => {
    expect.assertions(3);

    const { handler, open } = gated(sessions());
    const tokens: (string | null)[] = [];
    const submit = noting(tokens, onceThen(offline, refuse(401, "intake_session_invalid")));
    keepDraft();
    await sendAndSpeak({ [SESSIONS]: handler, [SUBMIT]: submit });
    open();
    await settle();

    expect(screen.getByRole("alert").textContent).toBe(m.intake_error_failed());

    press(m.intake_submit());
    await settle();

    expect(screen.getByText(m.intake_sent_already({ studio: STUDIO_NAME }))).toBeDefined();
    expect(tokens).toStrictEqual(["t1", "t1"]);
  });

  it("is told what happened while there was no form on the page, and tries again in the same session", async () => {
    expect.assertions(5);

    const session = gated(sessions());
    const reopened = gated(rules());
    let opened = rules();
    const tokens: (string | null)[] = [];
    const submit = noting(tokens, onceThen(offline, refuse(401, "intake_session_invalid")));
    keepDraft();
    const routes = { [INTAKE]: (request: Request) => opened(request), [SESSIONS]: session.handler, [SUBMIT]: submit };
    const seen = visit(routes, "#summary");
    await on(m.intake_step_summary());
    press(m.intake_submit());
    await settle();
    opened = reopened.handler;
    await speak("en");
    session.open();
    await settle();

    // The session started and its submit went unanswered, all with the page still opening.
    expect([screen.queryAllByRole("heading", { level: 1 }), tokens]).toStrictEqual([[], ["t1"]]);

    reopened.open();
    await settle();

    expect(screen.getByRole("alert").textContent).toBe(m.intake_error_failed());
    expect(isHeld()).toBe(false);

    press(m.intake_submit());
    await settle();

    expect(screen.getByText(m.intake_sent_already({ studio: STUDIO_NAME }))).toBeDefined();
    expect([tokens, bodies(seen, SESSIONS).length]).toStrictEqual([["t1", "t1"], 1]);
  });

  it("gives the form back when the studio refuses", async () => {
    expect.assertions(2);

    const { handler, open } = gated(refuse(429, "too_many_intakes"));
    keepDraft();
    await sendAndSpeak({ [SUBMIT]: handler });

    expect(isHeld()).toBe(true);

    open();
    await settle();

    expect(isHeld()).toBe(false);
  });

  it("puts an image added meanwhile in the session that is starting", async () => {
    expect.assertions(2);

    const { handler, open } = gated(sessions());
    const tokens: (string | null)[] = [];
    keepDraft();
    const seen = visit({ [SESSIONS]: handler, [UPLOADS]: noting(tokens, offline) });
    await on(m.intake_step_idea());
    await addImage();
    await speak("en");
    await on(m.intake_step_idea());
    await addImage();
    open();
    await settle();

    expect(tokens).toStrictEqual(["t1"]);
    expect(bodies(seen, SESSIONS)).toHaveLength(1);
  });

  it("does not hold another visit's request", async () => {
    expect.assertions(2);

    const { handler, open } = gated(taken);
    keepDraft();
    const { history, seen } = await visitFromStudio({ [SUBMIT]: handler });
    await goToSummary();
    press(m.intake_submit());
    await settle();
    act(() => {
      history.push(STUDIO);
    });
    await settle();
    act(() => {
      history.push(PATH);
    });
    await goToSummary();

    expect(isHeld()).toBe(false);

    press(m.intake_submit());
    await settle();

    expect(bodies(seen, SUBMIT)).toHaveLength(2);

    open();
    await settle();
  });

  it("gives up on a request that is never answered, and says that nobody knows", async () => {
    expect.assertions(3);

    const minute = new AbortController();
    const timeout = vi.spyOn(AbortSignal, "timeout").mockReturnValue(minute.signal);
    keepDraft();
    await sendAndSpeak({ [SUBMIT]: never });

    expect(timeout).toHaveBeenCalledWith(60_000);

    minute.abort();
    await settle();

    expect(screen.getByRole("alert").textContent).toBe(m.intake_error_failed());
    expect(isHeld()).toBe(false);
  });
});
