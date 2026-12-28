import { cleanup, fireEvent, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { ClientList } from "./ClientList.tsx";
import { ClientPrivacy } from "./ClientPrivacy.tsx";

const ANA_ID = "00000000-0000-4000-8000-000000000001";
const ERASE = `DELETE /clients/${ANA_ID}`;
const EXPORT = `GET /clients/${ANA_ID}/export`;
const LIST = "GET /clients";

function Client(): ReactElement {
  return <ClientPrivacy clientId={ANA_ID} name="Ana Sousa" />;
}

function List(): ReactElement {
  return <ClientList studioSlug="demo" />;
}

function show(routes: Routes): ReturnType<typeof stubApi> {
  const seen = stubApi({ [LIST]: json(200, { items: [], total: 0 }), ...routes });
  renderRoutes({ "/app/clients/$clientId": Client, "/app/clients": List }, `/app/clients/${ANA_ID}`);
  return seen;
}

async function askToErase(): Promise<void> {
  fireEvent.click(await screen.findByRole("button", { name: m.client_erase() }));
  await screen.findByRole("dialog", { name: m.client_erase_title() });
}

function confirm(): void {
  fireEvent.click(screen.getByRole("button", { name: m.client_erase_confirm() }));
}

describe(ClientPrivacy, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("asks first, with who it is and that past totals change", async () => {
    expect.assertions(4);

    const seen = show({});
    await askToErase();

    expect(screen.getByText(m.client_erase_body({ name: "Ana Sousa" }))).toBeDefined();
    expect(screen.getByText(m.client_erase_totals())).toBeDefined();
    expect(screen.getByText(m.client_erase_export_first())).toBeDefined();

    fireEvent.click(screen.getByRole("button", { name: m.common_cancel() }));

    expect(seen).toHaveLength(0);
  });

  it("deletes the client, and the list says so once", async () => {
    expect.assertions(3);

    show({ [ERASE]: json(200, { calendarEventsLeft: 0 }) });
    await askToErase();
    confirm();

    const words = await screen.findByText(m.client_erased());

    expect(document.activeElement?.contains(words)).toBe(true);
    expect(screen.queryByText(m.client_erased_calendar({ count: "0" }))).toBeNull();

    cleanup();
    renderRoutes({ "/app/clients": List }, "/app/clients");
    await screen.findByText(m.clients_empty());

    expect(screen.queryByText(m.client_erased())).toBeNull();
  });

  it("says how many sessions the studio has to delete by hand in a calendar", async () => {
    expect.assertions(1);

    show({ [ERASE]: json(200, { calendarEventsLeft: 2 }) });
    await askToErase();
    confirm();

    await expect(screen.findByText(m.client_erased_calendar({ count: "2" }))).resolves.toBeDefined();
  });

  it("stays on the client, with why, when the deletion fails", async () => {
    expect.assertions(2);

    show({ [ERASE]: json(500, { code: "internal", message: "x" }) });
    await askToErase();
    confirm();

    await expect(screen.findByText(m.client_erase_failed())).resolves.toBeDefined();
    expect(screen.getByRole("button", { name: m.client_erase() })).toBeDefined();
  });

  it("saves the file under the client's name", async () => {
    expect.assertions(2);

    const saved: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function click(this: HTMLAnchorElement) {
      saved.push(`${this.download} ${this.href}`);
    });
    const make = vi.fn<(file: Blob) => string>(() => "blob:file");
    vi.stubGlobal("URL", Object.assign(URL, { createObjectURL: make, revokeObjectURL: vi.fn<() => void>() }));
    show({ [EXPORT]: json(200, { any: "bytes" }) });
    fireEvent.click(await screen.findByRole("button", { name: m.client_export() }));

    await vi.waitUntil(() => saved.length > 0);

    expect(saved).toStrictEqual([`${m.client_export_file({ name: "Ana Sousa" })}.zip blob:file`]);
    expect(make.mock.calls[0]?.[0].size).toBeGreaterThan(0);
  });

  it("says when the file could not be had", async () => {
    expect.assertions(1);

    show({ [EXPORT]: json(500, { code: "internal", message: "x" }) });
    fireEvent.click(await screen.findByRole("button", { name: m.client_export() }));

    await expect(screen.findByText(m.client_export_failed())).resolves.toBeDefined();
  });
});
