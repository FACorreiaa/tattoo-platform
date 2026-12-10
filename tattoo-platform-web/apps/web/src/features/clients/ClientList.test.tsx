import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { held, json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { ClientList } from "./ClientList.tsx";

const ITEMS = [
  { id: "00000000-0000-0000-0000-000000000001", name: "Ana Sousa", email: "ana@example.test", instagramHandle: "@ana" },
  { id: "00000000-0000-0000-0000-000000000002", name: "Bruno Lima" },
];

function show(): void {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <ClientList studioSlug="demo" />
    </QueryClientProvider>,
  );
}

describe(ClientList, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("shows skeleton rows, not a spinner, while loading", async () => {
    expect.assertions(3);

    const response = held();
    stubApi({ "GET /clients": response.handler });
    show();

    expect(screen.getAllByTestId("client-skeleton").length).toBeGreaterThan(0);
    expect(document.querySelector("[data-slot=spinner]")).toBeNull();

    response.release(Response.json({ items: ITEMS, total: 2 }));

    await expect(screen.findAllByTestId("client-row")).resolves.toHaveLength(2);
  });

  it("lists every client as a row of a list, with the total", async () => {
    expect.assertions(4);

    stubApi({ "GET /clients": json(200, { items: ITEMS, total: 2 }) });
    show();
    const rows = await screen.findAllByTestId("client-row");
    const list = screen.getByRole("list");

    expect(rows.map((row) => row.tagName)).toStrictEqual(["LI", "LI"]);
    expect(rows.map((row) => row.parentElement)).toStrictEqual([list, list]);
    expect(rows[0]?.textContent).toContain("ana@example.test");
    expect(screen.getByText(m.clients_total({ count: "2" }))).toBeDefined();
  });

  it("says what will appear here when there are no clients", async () => {
    expect.assertions(2);

    stubApi({ "GET /clients": json(200, { items: [], total: 0 }) });
    show();

    await expect(screen.findByText(m.clients_empty())).resolves.toBeDefined();
    expect(screen.queryAllByTestId("client-row")).toHaveLength(0);
  });

  it("offers a retry when the list cannot be loaded", async () => {
    expect.assertions(1);

    stubApi({
      "GET /clients": onceThen(json(500, { code: "internal", message: "x" }), json(200, { items: ITEMS, total: 2 })),
    });
    show();
    fireEvent.click(await screen.findByRole("button", { name: m.common_retry() }));

    await expect(screen.findAllByTestId("client-row")).resolves.toHaveLength(2);
  });
});
