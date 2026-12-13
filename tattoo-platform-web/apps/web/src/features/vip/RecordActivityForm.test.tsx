import { cleanup, fireEvent, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { RecordActivityForm } from "./RecordActivityForm.tsx";

const ANA_ID = "00000000-0000-4000-8000-000000000001";
const RECORD = `POST /clients/${ANA_ID}/events`;
const STORED = {
  id: "20000000-0000-4000-8000-000000000001",
  kind: "session",
  valueCents: 1250,
  occurredAt: "2026-12-13T12:00:00Z",
  voided: false,
};

function show(routes: Routes): ReturnType<typeof stubApi> {
  const seen = stubApi(routes);
  function Page(): ReactElement {
    return <RecordActivityForm studioSlug="demo" clientId={ANA_ID} />;
  }
  renderRoutes({ "/app/clients/$clientId": Page }, `/app/clients/${ANA_ID}`);
  return seen;
}

describe(RecordActivityForm, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("sends “12,50 €” as 1250 cents, with no date when it is today", async () => {
    expect.assertions(2);

    const seen = show({ [RECORD]: json(201, STORED) });
    fireEvent.change(await screen.findByLabelText(m.record_kind_label()), { target: { value: "session" } });
    fireEvent.change(screen.getByLabelText(m.record_value_label()), { target: { value: "12,50 €" } });
    fireEvent.click(screen.getByRole("button", { name: m.record_submit() }));

    await expect(screen.findByText(m.record_saved())).resolves.toBeDefined();
    expect(seen.find(({ key }) => key === RECORD)?.body).toStrictEqual({ kind: "session", valueCents: 1250 });
  });

  it("hides the amount for a reply and a kept booking, and sends 0 cents", async () => {
    expect.assertions(3);

    const seen = show({ [RECORD]: json(201, { ...STORED, kind: "reply", valueCents: 0 }) });
    const kind = await screen.findByLabelText(m.record_kind_label());
    fireEvent.change(screen.getByLabelText(m.record_value_label()), { target: { value: "40" } });
    fireEvent.change(kind, { target: { value: "booking_kept" } });

    expect(screen.queryByLabelText(m.record_value_label())).toBeNull();

    fireEvent.change(kind, { target: { value: "reply" } });

    expect(screen.queryByLabelText(m.record_value_label())).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: m.record_submit() }));
    await screen.findByText(m.record_saved());

    expect(seen.find(({ key }) => key === RECORD)?.body).toStrictEqual({ kind: "reply", valueCents: 0 });
  });

  it("refuses an amount that is not euros, and asks nothing", async () => {
    expect.assertions(2);

    const seen = show({ [RECORD]: json(201, STORED) });
    fireEvent.change(await screen.findByLabelText(m.record_value_label()), { target: { value: "doze" } });
    fireEvent.click(screen.getByRole("button", { name: m.record_submit() }));

    await expect(screen.findByText(m.record_value_invalid())).resolves.toBeDefined();
    expect(seen.filter(({ key }) => key === RECORD)).toHaveLength(0);
  });

  it("shows the API's invalid_event_value at the amount", async () => {
    expect.assertions(1);

    show({ [RECORD]: json(422, { code: "invalid_event_value", message: "bad value" }) });
    fireEvent.change(await screen.findByLabelText(m.record_value_label()), { target: { value: "12" } });
    fireEvent.click(screen.getByRole("button", { name: m.record_submit() }));

    await expect(screen.findByText(m.record_value_invalid())).resolves.toBeDefined();
  });
});
