import { screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { ClientList } from "@/features/clients/ClientList.tsx";
import { useRecheckSession } from "@/features/session/useMe.ts";
import { m } from "@/paraglide/messages.js";
import { renderConsole, resetConsole } from "@/testing/console.tsx";
import { json, onceThen, pause, stubApi } from "@/testing/stubApi.ts";

import { ACTIVE, ENDED, guestMe } from "./spotFixtures.ts";

const INACTIVE = json(403, { code: "guest_spot_inactive", message: "x" });

/** The real client list, as the console's index page mounts it. */
function Clients(): ReactElement {
  return <ClientList studioSlug="demo" onSessionLost={useRecheckSession()} />;
}

describe("a guest whose spot closes mid-session", () => {
  afterEach(resetConsole);

  it("gets the spot's status in place of the page: a 403 guest_spot_inactive rechecks /me once", async () => {
    expect.hasAssertions();

    const active = json(200, guestMe(ACTIVE));
    const ended = json(200, guestMe(ENDED));
    const seen = stubApi({ "GET /me": onceThen(active, ended), "GET /clients": INACTIVE });
    renderConsole(Clients);

    await expect(screen.findByText(m.spot_ended())).resolves.toBeDefined();

    expect(seen.filter(({ key }) => key === "GET /me")).toHaveLength(2);
    expect(seen.filter(({ key }) => key === "GET /clients")).toHaveLength(1);
  });

  it("does not loop when /me still says the spot is active", async () => {
    expect.hasAssertions();

    const seen = stubApi({ "GET /me": json(200, guestMe(ACTIVE)), "GET /clients": INACTIVE });
    renderConsole(Clients);

    await expect(screen.findByText(m.guest_spot_inactive())).resolves.toBeDefined();

    await waitFor(() => {
      expect(seen.filter(({ key }) => key === "GET /me")).toHaveLength(2);
    });

    // Long enough for a loop to show: each round trip here takes a few milliseconds.
    await pause(300);

    expect(seen.filter(({ key }) => key === "GET /me")).toHaveLength(2);
    expect(seen.filter(({ key }) => key === "GET /clients")).toHaveLength(1);
  });
});
