// `locale` and `activeTenant` are `null` in the API's own answers.
/* oxlint-disable unicorn/no-null */
import { cleanup, fireEvent, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { empty, json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { RequireSession } from "./RequireSession.tsx";

const DEMO = { slug: "demo", name: "Estúdio Tinta Demo", defaultLocale: "pt-PT" };
const OUTRO = { slug: "outro", name: "Outro Estúdio", defaultLocale: "pt-PT" };
const TENANT_ID = "7e6a09bb-d4bd-4bf7-8d18-075bc5e5c6fa";
const SIGNED_IN = {
  email: "demo@estudio.test",
  locale: null,
  activeTenantId: TENANT_ID,
  activeTenant: DEMO,
  memberships: [{ tenant: DEMO, role: "owner" }],
  uploadsAvailable: true,
};
const UNAUTHENTICATED = { code: "unauthenticated", message: "Not signed in." };

function Console(): ReactElement {
  return <RequireSession>{({ studio }) => <p>{`console of ${studio.name}`}</p>}</RequireSession>;
}

function LoginStub(): ReactElement {
  return <p>login page</p>;
}

function open(): ReturnType<typeof renderRoutes> {
  return renderRoutes({ "/app": Console, "/login": LoginStub }, "/app");
}

describe(RequireSession, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("sends a signed-out visitor to /login", async () => {
    expect.assertions(2);

    stubApi({ "GET /me": json(401, UNAUTHENTICATED) });
    const app = open();

    await expect(screen.findByText("login page")).resolves.toBeDefined();
    expect(app.pathname()).toBe("/login");
  });

  it("renders the console for the active studio", async () => {
    expect.assertions(1);

    stubApi({ "GET /me": json(200, SIGNED_IN) });
    open();

    await expect(screen.findByText("console of Estúdio Tinta Demo")).resolves.toBeDefined();
  });

  it("shows a calm 'no studio yet' page, not an error, to a user with no membership", async () => {
    expect.assertions(4);

    stubApi({ "GET /me": json(200, { ...SIGNED_IN, activeTenant: null, activeTenantId: null, memberships: [] }) });
    open();
    const page = await screen.findByTestId("no-studio");

    expect(page.textContent).toContain(m.no_studio_title());
    expect(page.textContent).toContain(m.session_signed_in_as({ email: "demo@estudio.test" }));
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByRole("button", { name: m.session_sign_out() })).toBeDefined();
  });

  it("signs out: POST /auth/logout, then /login", async () => {
    expect.assertions(2);

    const seen = stubApi({
      "GET /me": json(200, { ...SIGNED_IN, activeTenant: null, activeTenantId: null, memberships: [] }),
      "POST /auth/logout": empty(),
    });
    const app = open();
    fireEvent.click(await screen.findByRole("button", { name: m.session_sign_out() }));
    await screen.findByText("login page");

    expect(seen.map(({ key }) => key)).toContain("POST /auth/logout");
    expect(app.pathname()).toBe("/login");
  });

  it("stays signed in and says so when the logout request fails", async () => {
    expect.assertions(3);

    const seen = stubApi({
      "GET /me": json(200, { ...SIGNED_IN, activeTenant: null, activeTenantId: null, memberships: [] }),
      "POST /auth/logout": json(500, { code: "internal", message: "x" }),
    });
    const app = open();
    fireEvent.click(await screen.findByRole("button", { name: m.session_sign_out() }));

    // The cookie is HttpOnly: only the server ends the session, so a failed request must not look
    // like a sign-out on a shared device.
    await expect(screen.findByText(m.session_sign_out_failed())).resolves.toBeDefined();
    expect(app.pathname()).toBe("/app");
    expect(seen.map(({ key }) => key)).toContain("POST /auth/logout");
  });

  it("treats a logout answered 401 as signed out: the session was already gone", async () => {
    expect.assertions(1);

    stubApi({
      "GET /me": json(200, { ...SIGNED_IN, activeTenant: null, activeTenantId: null, memberships: [] }),
      "POST /auth/logout": json(401, UNAUTHENTICATED),
    });
    const app = open();
    fireEvent.click(await screen.findByRole("button", { name: m.session_sign_out() }));
    await screen.findByText("login page");

    expect(app.pathname()).toBe("/login");
  });

  it("offers a failed load a retry instead of signing the user out", async () => {
    expect.assertions(2);

    const seen = stubApi({ "GET /me": onceThen(json(500, { code: "internal", message: "x" }), json(200, SIGNED_IN)) });
    open();
    fireEvent.click(await screen.findByRole("button", { name: m.common_retry() }));

    await expect(screen.findByText("console of Estúdio Tinta Demo")).resolves.toBeDefined();
    expect(seen.filter(({ key }) => key === "GET /me")).toHaveLength(2);
  });

  describe("studio chooser", () => {
    const CHOOSING = {
      ...SIGNED_IN,
      activeTenant: null,
      activeTenantId: null,
      memberships: [
        { tenant: DEMO, role: "owner" },
        { tenant: OUTRO, role: "artist" },
      ],
    };

    it("lists every studio as a button when none is active", async () => {
      expect.assertions(3);

      stubApi({ "GET /me": json(200, CHOOSING) });
      open();

      await expect(screen.findByRole("heading", { name: m.chooser_title() })).resolves.toBeDefined();
      expect(screen.getByRole("button", { name: "Estúdio Tinta Demo" })).toBeDefined();
      expect(screen.getByRole("button", { name: "Outro Estúdio" })).toBeDefined();
    });

    it("sets the chosen studio active, then reloads /me and opens it", async () => {
      expect.assertions(2);

      const seen = stubApi({
        "GET /me": onceThen(json(200, CHOOSING), json(200, { ...CHOOSING, activeTenant: OUTRO })),
        "PUT /me/active-tenant": empty(),
      });
      open();
      fireEvent.click(await screen.findByRole("button", { name: "Outro Estúdio" }));

      await expect(screen.findByText("console of Outro Estúdio")).resolves.toBeDefined();
      expect(seen.find(({ key }) => key === "PUT /me/active-tenant")?.body).toStrictEqual({ slug: "outro" });
    });

    it("says so when the studio cannot be opened, and stays on the list", async () => {
      expect.assertions(2);

      stubApi({
        "GET /me": json(200, CHOOSING),
        "PUT /me/active-tenant": json(403, { code: "not_a_member", message: "x" }),
      });
      open();
      fireEvent.click(await screen.findByRole("button", { name: "Outro Estúdio" }));

      await expect(screen.findByText(m.chooser_failed())).resolves.toBeDefined();
      await expect(screen.findByRole("button", { name: "Estúdio Tinta Demo" })).resolves.toBeDefined();
    });
  });
});
