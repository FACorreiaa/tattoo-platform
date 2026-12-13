import { cleanup, fireEvent, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { formatDay } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import { GRANTED, LEFT, NO_CONSENTS } from "./consentFixtures.ts";
import { ConsentPanel } from "./ConsentPanel.tsx";

const ANA_ID = "00000000-0000-4000-8000-000000000001";
function show(consents: typeof NO_CONSENTS): void {
  stubApi({ [`GET /clients/${ANA_ID}/consents`]: json(200, consents) });
  function Page(): ReactElement {
    return <ConsentPanel studioSlug="demo" clientId={ANA_ID} />;
  }
  renderRoutes({ "/app/clients/$clientId": Page }, `/app/clients/${ANA_ID}`);
}

describe(ConsentPanel, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("says each channel has no consent yet, and offers to record one per channel", async () => {
    expect.assertions(2);

    show(NO_CONSENTS);
    const record = m.consent_record({ channel: m.consent_channel_whatsapp() });

    await expect(screen.findAllByText(m.consent_none())).resolves.toHaveLength(2);
    expect(screen.getByRole("button", { name: record })).toBeDefined();
  });

  it("shows the current state with its day and proof, an unsubscribe link in words, and the history", async () => {
    expect.assertions(4);

    show({ current: { email: LEFT }, history: { items: [LEFT, GRANTED], total: 2 } });
    const date = formatDay(LEFT.createdAt);
    const status = m.consent_status_on({ status: m.consent_status_withdrawn(), date });
    const proof = m.consent_proof_line({ proof: m.consent_proof_unsubscribe_link() });

    await expect(screen.findByText(status)).resolves.toBeDefined();
    expect(screen.getAllByText(proof)).not.toHaveLength(0);

    const history = screen.getByRole("button", { name: m.consent_history({ count: "2" }) });
    fireEvent.click(history);

    expect(history.getAttribute("aria-expanded")).toBe("true");
    expect(screen.queryByText("unsubscribe_link")).toBeNull();
  });
});
