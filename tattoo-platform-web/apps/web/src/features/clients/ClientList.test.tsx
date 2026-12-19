// `tier` is `null` in the API's own answers for a client with none.
/* oxlint-disable unicorn/no-null */
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { RenderedRoutes } from "@/testing/renderRoutes.tsx";
import { held, json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { ClientList } from "./ClientList.tsx";

const ANA_ID = "00000000-0000-4000-8000-000000000001";
const ITEMS = [
  {
    id: ANA_ID,
    name: "Ana Sousa",
    email: "ana@example.test",
    instagramHandle: "ana.tattoo",
    createdAt: "2026-12-01T10:00:00Z",
    tier: null,
  },
  { id: "00000000-0000-4000-8000-000000000002", name: "Bruno Lima", createdAt: "2026-12-02T10:00:00Z", tier: null },
];
const DEBOUNCE_MS = 250;

const sessionLost = vi.fn<() => void>();

function Page(): ReactElement {
  return <ClientList studioSlug="demo" onSessionLost={sessionLost} />;
}

function show(initial = "/app"): RenderedRoutes {
  return renderRoutes({ "/app": Page }, initial);
}

function requestsFor(seen: { key: string; query: string }[], query: string): number {
  return seen.filter((request) => request.key === "GET /clients" && request.query === query).length;
}

describe(ClientList, () => {
  afterEach(() => {
    vi.useRealTimers();
    cleanup();
    vi.unstubAllGlobals();
    sessionLost.mockReset();
  });

  it("shows skeleton rows, not a spinner, while loading", async () => {
    expect.assertions(3);

    const response = held();
    stubApi({ "GET /clients": response.handler });
    show();

    await expect(screen.findAllByTestId("client-skeleton")).resolves.not.toHaveLength(0);
    expect(document.querySelector("[data-slot=spinner]")).toBeNull();

    response.release(Response.json({ items: ITEMS, total: 2 }));

    await expect(screen.findAllByTestId("client-row")).resolves.toHaveLength(2);
  });

  it("lists every client as a row that links to the client, with the total", async () => {
    expect.assertions(5);

    stubApi({ "GET /clients": json(200, { items: ITEMS, total: 2 }) });
    show();
    const rows = await screen.findAllByTestId("client-row");

    expect(rows.map((row) => row.tagName)).toStrictEqual(["LI", "LI"]);
    expect(rows[0]?.textContent).toContain("ana@example.test");
    expect(screen.getByRole("link", { name: /Ana Sousa/u }).getAttribute("href")).toBe(`/app/clients/${ANA_ID}`);
    expect(screen.getByText(m.clients_total({ count: "2" }))).toBeDefined();
    expect(rows[1]?.textContent).toBe("Bruno Lima");
  });

  it("shows Instagram handles with their @", async () => {
    expect.assertions(1);

    stubApi({ "GET /clients": json(200, { items: ITEMS, total: 2 }) });
    show();

    await expect(screen.findByText("@ana.tattoo")).resolves.toBeDefined();
  });

  it("offers a new client", async () => {
    expect.assertions(1);

    stubApi({ "GET /clients": json(200, { items: ITEMS, total: 2 }) });
    show();
    const link = await screen.findByRole("link", { name: m.clients_new() });

    expect(link.getAttribute("href")).toBe("/app/clients/new");
  });

  it("says what will appear here when there are no clients", async () => {
    expect.assertions(2);

    stubApi({ "GET /clients": json(200, { items: [], total: 0 }) });
    show();

    await expect(screen.findByText(m.clients_empty())).resolves.toBeDefined();
    expect(screen.queryAllByTestId("client-row")).toHaveLength(0);
  });

  it("offers a retry when the list cannot be loaded, after its own one retry", async () => {
    expect.assertions(1);

    const failure = json(500, { code: "internal", message: "x" });
    const recovered = onceThen(failure, json(200, { items: ITEMS, total: 2 }));
    stubApi({ "GET /clients": onceThen(failure, recovered) });
    show();
    // The query's own retry waits a second first.
    fireEvent.click(await screen.findByRole("button", { name: m.common_retry() }, { timeout: 3000 }));

    await expect(screen.findAllByTestId("client-row")).resolves.toHaveLength(2);
  });

  it("searches 250 ms after the typing stops, and keeps the search in the address", async () => {
    expect.hasAssertions();

    const seen = stubApi({ "GET /clients": json(200, { items: ITEMS, total: 2 }) });
    const routes = show();
    await screen.findAllByTestId("client-row");
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    const field = screen.getByRole("searchbox", { name: m.clients_search_label() });
    fireEvent.change(field, { target: { value: "an" } });
    await act(() => vi.advanceTimersByTimeAsync(DEBOUNCE_MS - 1));
    fireEvent.change(field, { target: { value: "ana" } });
    await act(() => vi.advanceTimersByTimeAsync(DEBOUNCE_MS - 1));

    expect(requestsFor(seen, "?q=an") + requestsFor(seen, "?q=ana")).toBe(0);

    await act(() => vi.advanceTimersByTimeAsync(1));
    vi.useRealTimers();

    await waitFor(() => {
      expect(requestsFor(seen, "?q=ana")).toBe(1);
    });

    expect(routes.history.location.search).toBe("?q=ana");
    expect(requestsFor(seen, "?q=an")).toBe(0);
  });

  it("keeps the search on the page the list is on: /app/clients as well as the home", async () => {
    expect.hasAssertions();

    stubApi({ "GET /clients": json(200, { items: ITEMS, total: 2 }) });
    const routes = renderRoutes({ "/app": Page, "/app/clients": Page }, "/app/clients");
    await screen.findAllByTestId("client-row");
    fireEvent.change(screen.getByRole("searchbox", { name: m.clients_search_label() }), { target: { value: "ana" } });

    await waitFor(() => {
      expect(routes.history.location.search).toBe("?q=ana");
    });

    expect(routes.pathname()).toBe("/app/clients");
  });

  it("opens on the search in the address", async () => {
    expect.assertions(2);

    const seen = stubApi({ "GET /clients": json(200, { items: ITEMS.slice(0, 1), total: 1 }) });
    show("/app?q=ana");
    await screen.findAllByTestId("client-row");

    expect(requestsFor(seen, "?q=ana")).toBe(1);
    expect(screen.getByRole("searchbox", { name: m.clients_search_label() })).toHaveProperty("value", "ana");
  });

  it("says when nothing matches the search", async () => {
    expect.assertions(1);

    stubApi({ "GET /clients": json(200, { items: [], total: 0 }) });
    show("/app?q=zzz");

    await expect(screen.findByText(m.clients_no_match({ query: "zzz" }))).resolves.toBeDefined();
  });

  it.each([
    [401, "unauthenticated"],
    [403, "no_active_studio"],
  ])("rechecks the session on a %i %s", async (status, code) => {
    expect.hasAssertions();

    stubApi({ "GET /clients": json(status, { code, message: "x" }) });
    show();

    await waitFor(() => {
      expect(sessionLost).toHaveBeenCalledTimes(1);
    });
  });

  it("says a guest's spot is not active and rechecks the session once, without asking again", async () => {
    expect.hasAssertions();

    const seen = stubApi({ "GET /clients": json(403, { code: "guest_spot_inactive", message: "x" }) });
    show();

    await expect(screen.findByText(m.guest_spot_inactive())).resolves.toBeDefined();

    await waitFor(() => {
      expect(sessionLost).toHaveBeenCalledTimes(1);
    });

    expect(seen.filter(({ key }) => key === "GET /clients")).toHaveLength(1);
  });

  it("shows nothing of its own when the read is answered studio_changed: the console says it", async () => {
    expect.hasAssertions();

    const seen = stubApi({ "GET /clients": json(409, { code: "studio_changed", message: "x" }) });
    show();
    await waitFor(() => {
      expect(seen.filter(({ key }) => key === "GET /clients")).toHaveLength(1);
    });
    await waitFor(() => {
      expect(screen.queryAllByTestId("client-skeleton")).toHaveLength(0);
    });

    expect(screen.queryByText(m.clients_failed())).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByRole("button", { name: m.common_retry() })).toBeNull();
  });
});
