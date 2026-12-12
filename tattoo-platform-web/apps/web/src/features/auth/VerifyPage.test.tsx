import { cleanup, fireEvent, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { RenderedRoutes } from "@/testing/renderRoutes.tsx";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { empty, json, stubApi } from "@/testing/stubApi.ts";

import { VerifyPage } from "./VerifyPage.tsx";

const VERIFY = "POST /auth/magic-link/verify";

function ConsoleStub(): ReactElement {
  return <p>console</p>;
}

function LoginStub(): ReactElement {
  return <p>login page</p>;
}

let app: RenderedRoutes | undefined = undefined;

/** Browser history, as in the app: the router patches `history.replaceState` and re-matches on it. */
function visit(url: string): RenderedRoutes {
  app = renderRoutes({ "/auth/verify": VerifyPage, "/app": ConsoleStub, "/login": LoginStub }, url, "browser");
  return app;
}

describe(VerifyPage, () => {
  afterEach(() => {
    cleanup();
    app?.history.destroy();
    vi.unstubAllGlobals();
  });

  it("sends nothing until the person presses sign in, and keeps the link in the address meanwhile", async () => {
    expect.assertions(3);

    const seen = stubApi({ [VERIFY]: empty(204) });
    visit("/auth/verify?token=tok-wait");
    await screen.findByRole("button", { name: m.verify_sign_in() });

    expect(screen.getByRole("heading", { name: m.verify_ready_title() })).toBeDefined();
    expect(seen).toHaveLength(0);
    expect(globalThis.location.search).toBe("?token=tok-wait");
  });

  it("on press, posts the token once, then opens /app with the token gone from the address", async () => {
    expect.assertions(4);

    const seen = stubApi({ [VERIFY]: empty(204) });
    const { pathname } = visit("/auth/verify?token=tok-ok");
    const button = await screen.findByRole("button", { name: m.verify_sign_in() });
    fireEvent.click(button);
    fireEvent.click(button);
    await screen.findByText("console");

    expect(seen.filter(({ key }) => key === VERIFY)).toHaveLength(1);
    expect(seen[0]?.body).toStrictEqual({ token: "tok-ok" });
    expect(globalThis.location.search).toBe("");
    expect(pathname()).toBe("/app");
  });

  it("says the link expired or was used, offers a new one and drops the token, on 401", async () => {
    expect.assertions(5);

    const seen = stubApi({ [VERIFY]: json(401, { code: "invalid_link", message: "x" }) });
    visit("/auth/verify?token=tok-used");
    fireEvent.click(await screen.findByRole("button", { name: m.verify_sign_in() }));
    const action = await screen.findByRole("link", { name: m.verify_new_link() });

    expect(screen.getByRole("heading", { name: m.verify_invalid_title() })).toBeDefined();
    expect(screen.getByText(m.verify_invalid_body())).toBeDefined();
    expect(action.getAttribute("href")).toBe("/login");
    expect(seen).toHaveLength(1);
    expect(globalThis.location.search).toBe("");
  });

  it("treats a visit without a token as an unusable link and sends nothing", async () => {
    expect.assertions(2);

    const seen = stubApi({});
    visit("/auth/verify");

    await expect(screen.findByText(m.verify_invalid_body())).resolves.toBeDefined();
    expect(seen).toHaveLength(0);
  });

  it("tells a server or network failure apart from a used link, keeps the unspent link, and tries again", async () => {
    expect.assertions(4);

    const seen = stubApi({ [VERIFY]: json(500, { code: "internal", message: "x" }) });
    visit("/auth/verify?token=tok-500");
    fireEvent.click(await screen.findByRole("button", { name: m.verify_sign_in() }));

    await expect(screen.findByRole("heading", { name: m.verify_failed_title() })).resolves.toBeDefined();
    expect(screen.queryByText(m.verify_invalid_body())).toBeNull();
    // The link was not spent, so a reload must still be able to use it.
    expect(globalThis.location.search).toBe("?token=tok-500");

    fireEvent.click(screen.getByRole("button", { name: m.common_retry() }));
    await screen.findByRole("heading", { name: m.verify_failed_title() });
    await vi.waitFor(() => {
      expect(seen.filter(({ key }) => key === VERIFY)).toHaveLength(2);
    });
  });
});
