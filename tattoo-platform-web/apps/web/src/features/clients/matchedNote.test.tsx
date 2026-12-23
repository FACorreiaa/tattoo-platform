import { cleanup, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import { ClientDetail } from "./ClientDetail.tsx";
import type { MemberRole } from "./clientQueries.ts";
import { rememberMatched } from "./matchedNote.ts";

const ANA_ID = "00000000-0000-4000-8000-000000000001";
/** A guest's client page has the fewest sections, and the note is what counts here. */
const ROLE: MemberRole = "guest";
const PATH = `/app/clients/${ANA_ID}`;

function Page(): ReactElement {
  return <ClientDetail studioSlug="demo" clientId={ANA_ID} role={ROLE} />;
}

async function openClient(): Promise<void> {
  const ana = { id: ANA_ID, name: "Ana Sousa", createdAt: "2026-12-01T10:00:00Z", artists: [] };
  stubApi({ [`GET /clients/${ANA_ID}`]: json(200, ana) });
  renderRoutes({ "/app/clients/$clientId": Page }, PATH);
  await screen.findByRole("heading", { level: 1, name: "Ana Sousa" });
}

describe(rememberMatched, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("has the client's page say once that a request was linked to them", async () => {
    expect.assertions(2);

    rememberMatched(ANA_ID);
    await openClient();

    expect(screen.getByText(m.inbox_client_matched())).toBeDefined();

    cleanup();
    await openClient();

    expect(screen.queryByText(m.inbox_client_matched())).toBeNull();
  });

  it("says nothing on another client's page", async () => {
    expect.assertions(1);

    rememberMatched("00000000-0000-4000-8000-000000000002");
    await openClient();

    expect(screen.queryByText(m.inbox_client_matched())).toBeNull();
  });
});
