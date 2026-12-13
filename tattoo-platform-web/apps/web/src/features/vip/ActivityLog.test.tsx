import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { empty, json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { ActivityLog } from "./ActivityLog.tsx";
import { formatEuros } from "./vipFormat.ts";

const ANA_ID = "00000000-0000-4000-8000-000000000001";
const SESSION_ID = "20000000-0000-4000-8000-000000000001";
const REPLY_ID = "20000000-0000-4000-8000-000000000002";
const EVENTS = `GET /clients/${ANA_ID}/events`;
const VOID = `POST /clients/${ANA_ID}/events/${SESSION_ID}/void`;
const SESSION = {
  id: SESSION_ID,
  kind: "session",
  valueCents: 40_000,
  occurredAt: "2026-12-10T15:00:00Z",
  note: "Braço, linha fina",
  voided: false,
};
const REPLY = { id: REPLY_ID, kind: "reply", valueCents: 0, occurredAt: "2026-11-02T09:00:00Z", voided: true };
const LEDGER = { items: [SESSION, REPLY], total: 2 };

function show(routes: Routes): ReturnType<typeof stubApi> {
  const seen = stubApi(routes);
  function Page(): ReactElement {
    return <ActivityLog studioSlug="demo" clientId={ANA_ID} />;
  }
  renderRoutes({ "/app/clients/$clientId": Page }, `/app/clients/${ANA_ID}`);
  return seen;
}

function rows(): HTMLElement[] {
  return screen.getAllByTestId("event-row");
}

function row(index: number): HTMLElement {
  const found = rows()[index];
  if (found === undefined) {
    throw new Error(`no event row ${index}`);
  }
  return found;
}

/** The first "Anular" button: its name goes on to say which event. */
function firstVoid(): Promise<HTMLElement> {
  const name = new RegExp(`^${m.activity_void()}`, "u");
  return screen.findByRole("button", { name });
}

describe(ActivityLog, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("lists the events newest first, with the amount and the note", async () => {
    expect.assertions(4);

    show({ [EVENTS]: json(200, LEDGER) });
    await screen.findByText(m.event_kind_session());

    expect(within(row(0)).getByText(m.event_kind_session())).toBeDefined();
    expect(row(0).textContent).toContain(formatEuros(40_000));
    expect(row(0).textContent).toContain("Braço, linha fina");
    expect(row(1).textContent).toContain(m.event_kind_reply());
  });

  it("strikes a voided event through, says Anulado and offers no void", async () => {
    expect.assertions(3);

    show({ [EVENTS]: json(200, LEDGER) });
    await screen.findByText(m.event_kind_reply());

    expect(within(row(1)).getByText(m.activity_voided())).toBeDefined();
    expect(row(1).querySelector(".line-through")).not.toBeNull();
    expect(within(row(1)).queryAllByRole("button")).toHaveLength(0);
  });

  it("voids an event once confirmed, and shows it voided", async () => {
    expect.assertions(2);

    const seen = show({
      [EVENTS]: onceThen(json(200, LEDGER), json(200, { ...LEDGER, items: [{ ...SESSION, voided: true }, REPLY] })),
      [VOID]: empty(),
    });
    fireEvent.click(await firstVoid());
    fireEvent.click(screen.getByRole("button", { name: m.activity_void_confirm() }));

    await expect.poll(() => row(0).textContent).toContain(m.activity_voided());
    expect(seen.filter(({ key }) => key === VOID)).toHaveLength(1);
  });

  it("asks nothing when the void is cancelled", async () => {
    expect.assertions(2);

    const seen = show({ [EVENTS]: json(200, LEDGER), [VOID]: empty() });
    fireEvent.click(await firstVoid());
    fireEvent.click(screen.getByRole("button", { name: m.common_cancel() }));

    expect(screen.queryByRole("button", { name: m.activity_void_confirm() })).toBeNull();
    expect(seen.filter(({ key }) => key === VOID)).toHaveLength(0);
  });

  it("tells a guest they can only void what they recorded", async () => {
    expect.assertions(1);

    show({ [EVENTS]: json(200, LEDGER), [VOID]: json(404, { code: "event_not_found", message: "not yours" }) });
    fireEvent.click(await firstVoid());
    fireEvent.click(screen.getByRole("button", { name: m.activity_void_confirm() }));

    await expect(screen.findByText(m.event_not_found())).resolves.toBeDefined();
  });
});
