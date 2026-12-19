// `locale` and `activeTenant` are `null` in the API's own answers.
/* oxlint-disable unicorn/no-null */
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { apiClient, setActiveTenantId } from "@/lib/api.ts";
import { m } from "@/paraglide/messages.js";
import { renderNested, renderRoutes } from "@/testing/renderRoutes.tsx";
import { held, json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { ConsoleLayout } from "./ConsoleLayout.tsx";
import { queryClient } from "./queryClient.ts";

const TENANT_ID = "7e6a09bb-d4bd-4bf7-8d18-075bc5e5c6fa";
const OTHER_ID = "11111111-2222-4333-8444-555555555555";
const DEMO = { slug: "demo", name: "Estúdio Tinta Demo", defaultLocale: "pt-PT" };
const OUTRO = { slug: "outro", name: "Outro Estúdio", defaultLocale: "pt-PT" };
const ME = { email: "a@b.test", locale: null, memberships: [{ tenant: DEMO, role: "owner" }], uploadsAvailable: true };

/** A half-filled form inside the console: its state lives in the page, as a real form's does. */
function Draft(): ReactElement {
  return (
    <label>
      Nome
      <input name="name" />
    </label>
  );
}

describe(ConsoleLayout, () => {
  afterEach(() => {
    cleanup();
    queryClient.clear();
    setActiveTenantId(undefined);
    vi.unstubAllGlobals();
  });

  it("sends the studio it loaded as X-Tp-Tenant on later requests", async () => {
    expect.assertions(1);

    let header: string | null = null;
    stubApi({
      "GET /me": json(200, { ...ME, activeTenant: DEMO, activeTenantId: TENANT_ID }),
      "POST /auth/logout": (request) => {
        header = request.headers.get("X-Tp-Tenant");
        return new Response(undefined, { status: 204 });
      },
    });
    renderRoutes({ "/app": ConsoleLayout }, "/app");
    await screen.findAllByText("Estúdio Tinta Demo");
    await apiClient.POST("/auth/logout");

    expect(header).toBe(TENANT_ID);
  });

  it("rechecks /me and says so when a write answers 409 studio_changed", async () => {
    expect.assertions(2);

    const seen = stubApi({
      "GET /me": onceThen(
        json(200, { ...ME, activeTenant: DEMO, activeTenantId: TENANT_ID }),
        json(200, { ...ME, activeTenant: OUTRO, activeTenantId: OTHER_ID }),
      ),
      "POST /auth/logout": json(409, { code: "studio_changed", message: "x" }),
    });
    renderRoutes({ "/app": ConsoleLayout }, "/app");
    await screen.findAllByText("Estúdio Tinta Demo");
    await apiClient.POST("/auth/logout");

    await expect(screen.findByText(m.studio_changed())).resolves.toBeDefined();

    await waitFor(() => {
      expect(seen.filter(({ key }) => key === "GET /me")).toHaveLength(2);
    });
  });

  it("says so in the informational style, not as an error", async () => {
    expect.assertions(3);

    stubApi({
      "GET /me": onceThen(
        json(200, { ...ME, activeTenant: DEMO, activeTenantId: TENANT_ID }),
        json(200, { ...ME, activeTenant: OUTRO, activeTenantId: OTHER_ID }),
      ),
      "POST /auth/logout": json(409, { code: "studio_changed", message: "x" }),
    });
    renderRoutes({ "/app": ConsoleLayout }, "/app");
    await screen.findAllByText("Estúdio Tinta Demo");
    await apiClient.POST("/auth/logout");
    const text = await screen.findByText(m.studio_changed());
    const notice = text.closest("output");

    // An `output` is a polite live region (role status), where ErrorNote is an alert in `destructive`.
    expect(notice).not.toBeNull();
    expect(notice?.className).not.toContain("danger");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("clears the notice once /me shows this tab was in the active studio after all", async () => {
    expect.hasAssertions();

    const recheck = held();
    const seen = stubApi({
      "GET /me": onceThen(json(200, { ...ME, activeTenant: DEMO, activeTenantId: TENANT_ID }), recheck.handler),
      "POST /auth/logout": json(409, { code: "studio_changed", message: "x" }),
    });
    renderRoutes({ "/app": ConsoleLayout }, "/app");
    await screen.findAllByText("Estúdio Tinta Demo");
    await apiClient.POST("/auth/logout");

    await expect(screen.findByText(m.studio_changed())).resolves.toBeDefined();

    recheck.release(Response.json({ ...ME, activeTenant: DEMO, activeTenantId: TENANT_ID }));

    await waitFor(() => {
      expect(screen.queryByText(m.studio_changed())).toBeNull();
    });

    expect(seen.filter(({ key }) => key === "GET /me")).toHaveLength(2);
  });

  it("keeps the rendered studio's id until a background /me for another studio has been taken in", async () => {
    expect.assertions(3);

    const second = held();
    const headers: (string | null)[] = [];
    stubApi({
      "GET /me": onceThen(json(200, { ...ME, activeTenant: DEMO, activeTenantId: TENANT_ID }), second.handler),
      "POST /auth/logout": (request) => {
        headers.push(request.headers.get("X-Tp-Tenant"));
        return new Response(undefined, { status: 204 });
      },
    });
    renderRoutes({ "/app": ConsoleLayout }, "/app");
    await screen.findAllByText("Estúdio Tinta Demo");
    void queryClient.invalidateQueries({ queryKey: ["me"] });
    await apiClient.POST("/auth/logout");
    second.release(Response.json({ ...ME, activeTenant: OUTRO, activeTenantId: OTHER_ID }));

    await expect(screen.findByText(m.studio_changed())).resolves.toBeDefined();

    await apiClient.POST("/auth/logout");

    expect(headers[0]).toBe(TENANT_ID);
    expect(headers[1]).toBe(OTHER_ID);
  });

  it("resets the page, and any half-filled form, when the studio was switched in another tab", async () => {
    expect.assertions(2);

    stubApi({
      "GET /me": onceThen(
        json(200, { ...ME, activeTenant: DEMO, activeTenantId: TENANT_ID }),
        json(200, { ...ME, activeTenant: OUTRO, activeTenantId: OTHER_ID }),
      ),
    });
    renderNested(ConsoleLayout, Draft);
    fireEvent.change(await screen.findByLabelText("Nome"), { target: { value: "Ana" } });

    expect(screen.getByLabelText("Nome")).toHaveProperty("value", "Ana");

    void queryClient.invalidateQueries({ queryKey: ["me"] });
    await screen.findAllByText("Outro Estúdio");

    expect(screen.getByLabelText("Nome")).toHaveProperty("value", "");
  });
});
