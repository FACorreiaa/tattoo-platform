import { act, cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import type { SeenRequest } from "@/testing/stubApi.ts";

import { forgetDraft, markSent, readDraft, wasSent } from "./draftStorage.ts";
import {
  bodies,
  keepDraft,
  on,
  press,
  refuse,
  SESSIONS,
  settle,
  STUDIO_NAME,
  SUBMIT,
  type,
  visit,
} from "./intakeHarness.ts";

// Two tabs opened on one draft are one request, whichever of them sends it. The browser's storage is all they
// share: the other tab here is what it leaves there.

const DRAFT = "draft-1";
const DAY_MS = 86_400_000;

/** What another tab does to the browser's storage as it sends the draft `id`. */
function sentByAnotherTab(id = DRAFT): void {
  markSent("demo", id);
  forgetDraft("demo");
}

/** The browser tells the other tabs that the storage changed. A tab that was asleep may not hear it. */
async function tell(): Promise<void> {
  act(() => {
    globalThis.dispatchEvent(new StorageEvent("storage"));
  });
  await settle();
}

async function openSummary(): Promise<SeenRequest[]> {
  const seen = visit({}, "#summary");
  await on(m.intake_step_summary());
  return seen;
}

async function send(): Promise<void> {
  press(m.intake_submit());
  await settle();
}

function alreadyThere(): HTMLElement | null {
  return screen.queryByText(m.intake_sent_already({ studio: STUDIO_NAME }));
}

describe("a request open in two tabs", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
    keepDraft({ id: DRAFT });
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
    sessionStorage.clear();
  });

  it("says that it was sent as soon as the other tab sends it", async () => {
    expect.assertions(3);

    await openSummary();
    sentByAnotherTab();
    await tell();

    await expect(on(m.intake_sent_title())).resolves.toBeDefined();
    expect(alreadyThere()).not.toBeNull();
    expect(localStorage.getItem("tp-intake:demo")).toBeNull();
  });

  it("is not sent again by a tab that did not hear of it", async () => {
    expect.assertions(3);

    const seen = await openSummary();
    sentByAnotherTab();
    await send();

    expect(alreadyThere()).not.toBeNull();
    expect(bodies(seen, SUBMIT)).toHaveLength(0);
    expect(bodies(seen, SESSIONS)).toHaveLength(0);
  });

  it("is not changed in a tab that did not hear of it: that says so", async () => {
    expect.assertions(3);

    const seen = visit({}, "#contact");
    await on(m.intake_step_contact());
    sentByAnotherTab();
    type(m.intake_name_label(), "Ana Maria");
    await on(m.intake_sent_title());

    expect(alreadyThere()).not.toBeNull();
    expect(localStorage.getItem("tp-intake:demo")).toBeNull();
    expect(bodies(seen, SUBMIT)).toHaveLength(0);
  });

  it("is sent when what another tab sent was another request", async () => {
    expect.assertions(2);

    const seen = await openSummary();
    markSent("demo", "draft-0");
    await tell();
    await send();

    expect(screen.getByText(m.intake_sent_body({ studio: STUDIO_NAME }))).toBeDefined();
    expect(bodies(seen, SUBMIT)).toHaveLength(1);
  });

  it("leaves word for the other tabs once it is sent, and not when it is refused", async () => {
    expect.assertions(2);

    visit({ [SUBMIT]: refuse(422, "invalid_name") }, "#summary");
    await on(m.intake_step_summary());
    await send();

    expect(wasSent("demo", DRAFT)).toBe(false);

    cleanup();
    await openSummary();
    await send();

    expect(wasSent("demo", DRAFT)).toBe(true);
  });

  it("knows the request of an older tab after another one was sent", async () => {
    expect.assertions(2);

    const seen = await openSummary();
    sentByAnotherTab();
    markSent("demo", "draft-2");
    await send();

    expect(alreadyThere()).not.toBeNull();
    expect(bodies(seen, SUBMIT)).toHaveLength(0);
  });

  it("looks again when the browser brings the page back", async () => {
    expect.assertions(1);

    await openSummary();
    sentByAnotherTab();
    act(() => {
      globalThis.dispatchEvent(new Event("pageshow"));
    });
    await settle();

    expect(alreadyThere()).not.toBeNull();
  });

  // The other tab's submit has had no answer yet, or never will: the studio may have it.
  it("goes through the session another tab started, and is recognised when that one had arrived", async () => {
    expect.assertions(4);

    const tokens: (string | null)[] = [];
    const seen = visit(
      {
        [SUBMIT]: (request) => {
          tokens.push(request.headers.get("X-Tp-Intake"));
          return Response.json({ code: "intake_session_invalid", message: "x" }, { status: 401 });
        },
      },
      "#contact",
    );
    await on(m.intake_step_contact());
    const expiresAt = new Date(Date.now() + 2 * DAY_MS).toISOString();
    keepDraft({ id: DRAFT, token: "other", expiresAt, unanswered: true });
    // A change here does not lose the other tab's session.
    type(m.intake_name_label(), "Ana Maria");

    expect(readDraft("demo")).toMatchObject({ name: "Ana Maria", token: "other", unanswered: true });

    press(m.intake_next());
    await on(m.intake_step_summary());
    await send();

    expect(alreadyThere()).not.toBeNull();
    expect(tokens).toStrictEqual(["other"]);
    expect(bodies(seen, SESSIONS)).toHaveLength(0);
  });

  it("leaves the next request's draft alone in a tab that is still on the one before", async () => {
    expect.assertions(3);

    visit({}, "#contact");
    await on(m.intake_step_contact());
    sentByAnotherTab();
    keepDraft({ id: "draft-2", idea: "Outra ideia." });
    type(m.intake_name_label(), "Ana Maria");

    expect(readDraft("demo")).toMatchObject({ id: "draft-2", idea: "Outra ideia." });

    await on(m.intake_sent_title());

    expect(alreadyThere()).not.toBeNull();
    expect(readDraft("demo")).toMatchObject({ id: "draft-2", idea: "Outra ideia." });
  });

  it("is one request in a draft from before drafts had names", () => {
    keepDraft();

    expect(readDraft("demo").id).toBeDefined();
    expect(readDraft("demo").id).toBe(readDraft("demo").id);
  });

  it("gives a draft its name with its first answer, and another to the next request", async () => {
    expect.assertions(4);

    forgetDraft("demo");
    visit({}, "#contact");
    await on(m.intake_step_idea());
    type(m.intake_idea_label(), "Uma andorinha.");
    const { id } = readDraft("demo");

    expect(id).toBeDefined();

    type(m.intake_idea_label(), "Uma andorinha em voo.");

    expect(readDraft("demo").id).toBe(id);

    sentByAnotherTab(id);
    cleanup();
    visit({}, "#idea");
    await on(m.intake_step_idea());
    type(m.intake_idea_label(), "Um peixe.");

    expect(readDraft("demo").id).not.toBe(id);
    expect(screen.queryByRole("heading", { name: m.intake_sent_title() })).toBeNull();
  });
});
