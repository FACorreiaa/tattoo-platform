import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Routes } from "@/testing/stubApi.ts";
import { empty, json, pause, stubApi } from "@/testing/stubApi.ts";

import type { ConsentNoticeProps } from "./ConsentNotice.tsx";
import { LATER_KEY_PREFIX } from "./laterChoice.ts";
import { VisitorFooter } from "./VisitorFooter.tsx";

const STUDIO = "Estúdio Tinta Demo";
const VISITOR = "GET /public/studios/demo/visitor";
const CONSENT = "POST /public/studios/demo/visitor/consent";
/** Long enough for a dynamic import that was started to have run its module. */
const SETTLE_MS = 50;

// Counts how often the notice's module is asked for: the factory runs on the first `import()` only.
const notice = vi.hoisted(() => ({ loads: 0 }));
vi.mock(import("./ConsentNotice.tsx"), () => {
  notice.loads += 1;
  // oxlint-disable-next-line unicorn/consistent-function-scoping -- a mock factory is hoisted above the module's own scope
  function ConsentNotice({ studio, onAccept, onLater }: ConsentNoticeProps): ReactElement {
    return (
      <div>
        <p>{`notice for ${studio}`}</p>
        <button type="button" onClick={onAccept}>
          accept
        </button>
        <button type="button" onClick={onLater}>
          later
        </button>
      </div>
    );
  }
  return { ConsentNotice };
});

function visit(routes: Routes): ReturnType<typeof stubApi> {
  const seen = stubApi(routes);
  render(<VisitorFooter slug="demo" studio={STUDIO} />);
  return seen;
}

/** Waits until the visitor was asked for and anything that follows from the answer has had time to start. */
async function asked(seen: ReturnType<typeof stubApi>): Promise<void> {
  await waitFor(() => {
    if (!seen.some(({ key }) => key === VISITOR)) {
      throw new Error("the visitor was not asked for yet");
    }
  });
  await pause(SETTLE_MS);
}

// In this order: the first tests prove the notice's chunk was never asked for, the later ones load it.
describe(VisitorFooter, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    sessionStorage.clear();
  });

  it("does not load the notice for an unknown visitor, and shows nothing", async () => {
    expect.assertions(3);

    const seen = visit({ [VISITOR]: json(200, { known: false, consent: "unasked" }) });
    await asked(seen);

    expect(notice.loads).toBe(0);
    expect(screen.queryByText(`notice for ${STUDIO}`)).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("does not load the notice when the visitor lookup fails", async () => {
    expect.assertions(2);

    const seen = visit({ [VISITOR]: json(500, { code: "internal", message: "x" }) });
    await asked(seen);

    expect(notice.loads).toBe(0);
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("does not load the notice again in a session that said not now", async () => {
    expect.assertions(1);

    sessionStorage.setItem(`${LATER_KEY_PREFIX}demo`, "1");
    const seen = visit({ [VISITOR]: json(200, { known: true, firstName: "Ana", consent: "unasked" }) });
    await asked(seen);

    expect(notice.loads).toBe(0);
  });

  it("does not load the notice for a visitor who already accepted, and offers the way out", async () => {
    expect.assertions(2);

    visit({ [VISITOR]: json(200, { known: true, firstName: "Ana", consent: "granted" }) });

    await expect(screen.findByRole("button", { name: m.visitor_withdraw() })).resolves.toBeDefined();
    expect(notice.loads).toBe(0);
  });

  it("loads the notice for a known visitor who was never asked", async () => {
    expect.assertions(2);

    visit({ [VISITOR]: json(200, { known: true, firstName: "Ana", consent: "unasked" }) });

    await expect(screen.findByText(`notice for ${STUDIO}`)).resolves.toBeDefined();
    expect(notice.loads).toBe(1);
  });

  it("records the grant on accept, then shows the way out in place of the notice", async () => {
    expect.assertions(3);

    const seen = visit({
      [VISITOR]: json(200, { known: true, firstName: "Ana", consent: "unasked" }),
      [CONSENT]: empty(),
    });
    fireEvent.click(await screen.findByRole("button", { name: "accept" }));

    await expect(screen.findByRole("button", { name: m.visitor_withdraw() })).resolves.toBeDefined();
    expect(screen.queryByText(`notice for ${STUDIO}`)).toBeNull();
    expect(seen.find(({ key }) => key === CONSENT)?.body).toStrictEqual({ granted: true });
  });

  it("remembers not now for the session and posts nothing", async () => {
    expect.assertions(3);

    const seen = visit({ [VISITOR]: json(200, { known: true, firstName: "Ana", consent: "unasked" }) });
    fireEvent.click(await screen.findByRole("button", { name: "later" }));

    expect(screen.queryByText(`notice for ${STUDIO}`)).toBeNull();
    expect(sessionStorage.getItem(`${LATER_KEY_PREFIX}demo`)).toBe("1");
    expect(seen.some(({ key }) => key === CONSENT)).toBe(false);
  });

  it("withdraws on Deixar de partilhar and says so", async () => {
    expect.assertions(3);

    const seen = visit({
      [VISITOR]: json(200, { known: true, firstName: "Ana", consent: "granted" }),
      [CONSENT]: empty(),
    });
    fireEvent.click(await screen.findByRole("button", { name: m.visitor_withdraw() }));

    await expect(screen.findByText(m.visitor_withdrawn({ studio: STUDIO }))).resolves.toBeDefined();
    expect(screen.queryByRole("button", { name: m.visitor_withdraw() })).toBeNull();
    expect(seen.find(({ key }) => key === CONSENT)?.body).toStrictEqual({ granted: false });
  });

  it("keeps the way out and says so when withdrawing fails", async () => {
    expect.assertions(2);

    visit({
      [VISITOR]: json(200, { known: true, firstName: "Ana", consent: "granted" }),
      [CONSENT]: json(500, { code: "internal", message: "x" }),
    });
    fireEvent.click(await screen.findByRole("button", { name: m.visitor_withdraw() }));

    await expect(screen.findByText(m.visitor_withdraw_failed())).resolves.toBeDefined();
    expect(screen.getByRole("button", { name: m.visitor_withdraw() })).toBeDefined();
  });

  it("shows nothing more once the link no longer names anyone", async () => {
    expect.hasAssertions();

    visit({
      [VISITOR]: json(200, { known: true, firstName: "Ana", consent: "granted" }),
      [CONSENT]: json(404, { code: "visitor_unknown", message: "x" }),
    });
    const button = await screen.findByRole("button", { name: m.visitor_withdraw() });
    fireEvent.click(button);

    await waitFor(() => {
      expect(screen.queryByRole("button", { name: m.visitor_withdraw() })).toBeNull();
    });

    expect(screen.queryByText(m.visitor_withdraw_failed())).toBeNull();
  });
});
