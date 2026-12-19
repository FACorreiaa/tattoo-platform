// `locale` and `activeTenant` are `null` in the API's own answers.
/* oxlint-disable unicorn/no-null */
import { screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { ClientList } from "@/features/clients/ClientList.tsx";
import { m } from "@/paraglide/messages.js";
import { renderConsole, resetConsole } from "@/testing/console.tsx";
import { json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { useActiveSession } from "./activeSession.ts";
import { queryClient } from "./queryClient.ts";
import { useRecheckSession } from "./useMe.ts";

const DEMO_ID = "7e6a09bb-d4bd-4bf7-8d18-075bc5e5c6fa";
const OUTRO_ID = "11111111-2222-4333-8444-555555555555";
const DEMO = { slug: "demo", name: "Estúdio Tinta Demo", defaultLocale: "pt-PT" };
const OUTRO = { slug: "outro", name: "Outro Estúdio", defaultLocale: "pt-PT" };
const AT_DEMO = {
  email: "a@b.test",
  locale: null,
  memberships: [{ tenant: DEMO, role: "owner" }],
  uploadsAvailable: true,
};
const AT_OUTRO = { ...AT_DEMO, memberships: [{ tenant: OUTRO, role: "owner" }] };
const OUTRO_CLIENTS = {
  items: [{ id: "c1", name: "Cliente do Outro", createdAt: "2026-12-01T10:00:00Z", tier: null }],
  total: 1,
};

/** The headers `GET /clients` was sent with, in order. */
const reads: (string | null)[] = [];

/**
 * `GET /clients` as the API's access guard answers it once the session is at Outro: Outro's list to a
 * tab that names Outro (or no studio), 409 `studio_changed` to a tab that names another.
 */
function clientsAtOutro(request: Request): Response {
  const header = request.headers.get("X-Tp-Tenant");
  reads.push(header);
  return header === null || header === OUTRO_ID
    ? Response.json(OUTRO_CLIENTS)
    : Response.json({ code: "studio_changed", message: "x" }, { status: 409 });
}

/** The console's index page: the active studio's client list. */
function Clients(): ReactElement {
  const { studio } = useActiveSession();
  return <ClientList studioSlug={studio.slug} onSessionLost={useRecheckSession()} />;
}

describe("a read from a tab whose studio was switched in another tab", () => {
  afterEach(() => {
    resetConsole();
    reads.length = 0;
  });

  it("is refused, rechecks /me, says so once, and shows the new studio's data only under it", async () => {
    expect.hasAssertions();

    // The session is already at Outro; this tab rendered Demo from an older /me.
    const seen = stubApi({
      "GET /me": onceThen(
        json(200, { ...AT_DEMO, activeTenant: DEMO, activeTenantId: DEMO_ID }),
        json(200, { ...AT_OUTRO, activeTenant: OUTRO, activeTenantId: OUTRO_ID }),
      ),
      "GET /clients": clientsAtOutro,
    });
    renderConsole(Clients);

    await expect(screen.findByText("Cliente do Outro")).resolves.toBeDefined();

    expect(reads).toStrictEqual([DEMO_ID, OUTRO_ID]);
    expect(seen.filter(({ key }) => key === "GET /me")).toHaveLength(2);
    expect(queryClient.getQueryData(["clients", "demo", "list", ""])).toBeUndefined();
    expect(screen.getAllByText(m.studio_changed())).toHaveLength(1);
  });

  it("adds no page message of its own: the console's notice is the one", async () => {
    expect.hasAssertions();

    stubApi({
      "GET /me": onceThen(
        json(200, { ...AT_DEMO, activeTenant: DEMO, activeTenantId: DEMO_ID }),
        json(200, { ...AT_OUTRO, activeTenant: OUTRO, activeTenantId: OUTRO_ID }),
      ),
      "GET /clients": clientsAtOutro,
    });
    renderConsole(Clients);
    await screen.findByText("Cliente do Outro");

    expect(screen.queryByText(m.clients_failed())).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});
