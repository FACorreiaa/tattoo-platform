// `tier` is `null` in the API's own answers for a client with none.
/* oxlint-disable unicorn/no-null */
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import { ReferrerField } from "./ReferrerField.tsx";

const BEA = {
  id: "00000000-0000-4000-8000-000000000002",
  name: "Beatriz Lima",
  createdAt: "2026-12-01T10:00:00Z",
  tier: null,
};

const changed = vi.fn<(value: unknown) => void>();

function Field(): ReactElement {
  return <ReferrerField studioSlug="demo" value={undefined} onChange={changed} />;
}

describe(ReferrerField, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("rings the option the keyboard is on with the DESIGN.md focus ring", async () => {
    expect.hasAssertions();

    stubApi({ "GET /clients": json(200, { items: [BEA], total: 1 }) });
    renderRoutes({ "/": Field }, "/");
    const input = await screen.findByRole("combobox", { name: m.client_referrer_label() });
    act(() => {
      input.focus();
    });
    fireEvent.change(input, { target: { value: "bea" } });
    await screen.findByRole("option", { name: BEA.name });

    expect(screen.getByRole("dialog", { name: m.client_referrer_label() })).toBeDefined();

    fireEvent.keyDown(input, { key: "ArrowDown" });

    // Focus stays in the field (cmdk); the option the keyboard is on is aria-selected and carries the ring.
    await waitFor(() => {
      expect(screen.getByRole("option", { name: BEA.name }).getAttribute("aria-selected")).toBe("true");
    });

    expect(document.activeElement).toBe(input);
    expect(screen.getByRole("option", { name: BEA.name }).className).toMatch(
      /data-\[selected=true\]:outline-2 .*data-\[selected=true\]:outline-ring data-\[selected=true\]:outline-solid/u,
    );
  });
});
