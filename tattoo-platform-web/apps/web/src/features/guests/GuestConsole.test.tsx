import { fireEvent, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { useEffect, useState } from "react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { apiClient } from "@/lib/api.ts";
import { m } from "@/paraglide/messages.js";
import { renderConsole, resetConsole } from "@/testing/console.tsx";
import { json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { ACTIVE, guestMe, INVITED, SPOT_ID, TENANT_ID, UPCOMING } from "./spotFixtures.ts";

const CLIENTS = { items: [], total: 0 };

/** A page that asks for the client list as soon as it mounts, as the real one does. */
function ClientsProbe(): ReactElement {
  const [answered, setAnswered] = useState(false);
  useEffect(() => {
    async function load(): Promise<void> {
      await apiClient.GET("/clients");
      setAnswered(true);
    }
    void load();
  }, []);
  return <p>{answered ? "clients page" : "clients loading"}</p>;
}

describe("the console for a guest outside their window", () => {
  afterEach(resetConsole);

  it("shows the spot's status instead of the pages, so no client data is asked for", async () => {
    expect.assertions(2);

    const seen = stubApi({ "GET /me": json(200, guestMe(UPCOMING)), "GET /clients": json(200, CLIENTS) });
    renderConsole(ClientsProbe);
    await screen.findByRole("heading", { level: 1 });

    expect(screen.queryByText("clients loading")).toBeNull();
    expect(seen.map(({ key }) => key)).not.toContain("GET /clients");
  });

  it("gates a guest whose membership has no spot", async () => {
    expect.assertions(1);

    const seen = stubApi({ "GET /me": json(200, guestMe(undefined)), "GET /clients": json(200, CLIENTS) });
    renderConsole(ClientsProbe);
    await screen.findByText(m.guest_spot_inactive());

    expect(seen.map(({ key }) => key)).not.toContain("GET /clients");
  });

  it("shows the pages to a guest whose spot is active", async () => {
    expect.assertions(1);

    stubApi({ "GET /me": json(200, guestMe(ACTIVE)), "GET /clients": json(200, CLIENTS) });
    renderConsole(ClientsProbe);

    await expect(screen.findByText("clients page")).resolves.toBeDefined();
  });

  it("accepts through the API with the studio header, then reloads /me and opens the console", async () => {
    expect.assertions(3);

    const headers: (string | null)[] = [];
    const invited = json(200, guestMe(INVITED));
    const active = json(200, guestMe(ACTIVE));
    const accepted = { ...ACTIVE, userId: SPOT_ID, guestName: "Rita", email: "g@x.test", announce: false };
    const seen = stubApi({
      "GET /me": onceThen(invited, active),
      [`POST /guest-spots/${SPOT_ID}/accept`]: (request) => {
        headers.push(request.headers.get("X-Tp-Tenant"));
        return Response.json(accepted);
      },
      "GET /clients": json(200, CLIENTS),
    });
    renderConsole(ClientsProbe);
    fireEvent.click(await screen.findByRole("button", { name: m.spot_accept() }));

    await expect(screen.findByText("clients page")).resolves.toBeDefined();
    expect(headers).toStrictEqual([TENANT_ID]);
    expect(seen.filter(({ key }) => key === "GET /me")).toHaveLength(2);
  });

  it("says so when accepting fails, and stays on the invitation", async () => {
    expect.assertions(2);

    stubApi({
      "GET /me": json(200, guestMe(INVITED)),
      [`POST /guest-spots/${SPOT_ID}/accept`]: json(500, { code: "internal", message: "x" }),
    });
    renderConsole(ClientsProbe);
    fireEvent.click(await screen.findByRole("button", { name: m.spot_accept() }));

    await expect(screen.findByText(m.spot_accept_failed())).resolves.toBeDefined();
    expect(screen.getByRole("button", { name: m.spot_accept() })).toBeDefined();
  });
});
