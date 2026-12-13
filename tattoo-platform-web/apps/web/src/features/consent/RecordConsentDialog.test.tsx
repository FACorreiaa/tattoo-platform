import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { gated, json, pause, stubApi } from "@/testing/stubApi.ts";

import { CONSENT_WORDING_VERSION } from "./consentQueries.ts";
import { RecordConsentDialog } from "./RecordConsentDialog.tsx";

const ANA_ID = "00000000-0000-4000-8000-000000000001";
const RECORD = `POST /clients/${ANA_ID}/consents`;

function show(routes: Routes): ReturnType<typeof stubApi> {
  const seen = stubApi(routes);
  function Page(): ReactElement {
    return <RecordConsentDialog studioSlug="demo" clientId={ANA_ID} channel="email" />;
  }
  renderRoutes({ "/app/clients/$clientId": Page }, `/app/clients/${ANA_ID}`);
  return seen;
}

async function open(): Promise<HTMLElement> {
  const name = m.consent_record({ channel: m.consent_channel_email() });
  fireEvent.click(await screen.findByRole("button", { name }));
  return screen.findByRole("dialog");
}

function formOf(field: HTMLElement): HTMLFormElement {
  const form = field.closest("form");
  if (form === null) {
    throw new TypeError("the field is outside a form");
  }
  return form;
}

describe(RecordConsentDialog, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("shows the exact consent wording with its version", async () => {
    expect.assertions(2);

    show({});
    const dialog = await open();

    expect(within(dialog).getByText(m.consent_wording_email())).toBeDefined();
    expect(within(dialog).getByText(m.consent_wording_version({ version: CONSENT_WORDING_VERSION }))).toBeDefined();
  });

  it("refuses a proof under 3 characters and asks nothing", async () => {
    expect.assertions(2);

    const seen = show({});
    const dialog = await open();
    fireEvent.change(within(dialog).getByLabelText(m.consent_proof_label()), { target: { value: "ab" } });
    fireEvent.click(within(dialog).getByRole("button", { name: m.consent_save() }));

    await expect(within(dialog).findByText(m.consent_proof_invalid())).resolves.toBeDefined();
    expect(seen.filter(({ key }) => key === RECORD)).toHaveLength(0);
  });

  it("records the status and proof, then closes", async () => {
    expect.hasAssertions();

    const seen = show({
      [RECORD]: json(201, {
        id: "60000000-0000-4000-8000-000000000001",
        channel: "email",
        status: "withdrawn",
        proof: "Pediu ao balcão",
        wordingVersion: CONSENT_WORDING_VERSION,
        createdAt: "2026-12-12T10:00:00Z",
      }),
    });
    const dialog = await open();
    fireEvent.click(within(dialog).getByRole("radio", { name: m.consent_status_withdrawn() }));
    fireEvent.change(within(dialog).getByLabelText(m.consent_proof_label()), {
      target: { value: " Pediu ao balcão " },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: m.consent_save() }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    expect(seen.find(({ key }) => key === RECORD)?.body).toStrictEqual({
      channel: "email",
      status: "withdrawn",
      proof: "Pediu ao balcão",
    });
  });

  it("shows the API's invalid_proof at the proof field", async () => {
    expect.assertions(1);

    show({ [RECORD]: json(422, { code: "invalid_proof", message: "bad proof" }) });
    const dialog = await open();
    fireEvent.change(within(dialog).getByLabelText(m.consent_proof_label()), { target: { value: "Papel" } });
    fireEvent.click(within(dialog).getByRole("button", { name: m.consent_save() }));

    await expect(within(dialog).findByText(m.consent_proof_invalid())).resolves.toBeDefined();
  });

  it("records once when the form is submitted twice before the answer", async () => {
    expect.hasAssertions();

    const answer = gated(
      json(201, {
        id: "60000000-0000-4000-8000-000000000001",
        channel: "email",
        status: "granted",
        proof: "Formulário",
        wordingVersion: CONSENT_WORDING_VERSION,
        createdAt: "2026-12-12T10:00:00Z",
      }),
    );
    const seen = show({ [RECORD]: answer.handler });
    const dialog = await open();
    const proof = within(dialog).getByLabelText(m.consent_proof_label());
    fireEvent.change(proof, { target: { value: "Formulário" } });
    fireEvent.submit(formOf(proof));
    fireEvent.submit(formOf(proof));
    await pause(50);
    answer.open();
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    expect(seen.filter(({ key }) => key === RECORD)).toHaveLength(1);
  });
});
