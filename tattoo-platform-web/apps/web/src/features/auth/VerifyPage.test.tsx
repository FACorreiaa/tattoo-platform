import { cleanup, screen } from "@testing-library/react";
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

  it("posts the token once under StrictMode, after taking it out of the URL, then opens /app", async () => {
    expect.assertions(4);

    const seen = stubApi({ [VERIFY]: empty(204) });
    const { pathname } = visit("/auth/verify?token=tok-ok");
    await screen.findByText("console");

    expect(seen.filter(({ key }) => key === VERIFY)).toHaveLength(1);
    expect(seen[0]?.body).toStrictEqual({ token: "tok-ok" });
    expect(seen[0]?.search).toBe("");
    expect(pathname()).toBe("/app");
  });

  it("says the link expired or was used, and offers a new one, on 401", async () => {
    expect.assertions(4);

    const seen = stubApi({ [VERIFY]: json(401, { code: "invalid_link", message: "x" }) });
    visit("/auth/verify?token=tok-used");
    const action = await screen.findByRole("link", { name: m.verify_new_link() });

    expect(screen.getByRole("heading", { name: m.verify_invalid_title() })).toBeDefined();
    expect(screen.getByText(m.verify_invalid_body())).toBeDefined();
    expect(action.getAttribute("href")).toBe("/login");
    expect(seen).toHaveLength(1);
  });

  it("treats a visit without a token as an unusable link and sends nothing", async () => {
    expect.assertions(2);

    const seen = stubApi({});
    visit("/auth/verify");

    await expect(screen.findByText(m.verify_invalid_body())).resolves.toBeDefined();
    expect(seen).toHaveLength(0);
  });

  it("tells a server or network failure apart from a used link", async () => {
    expect.assertions(2);

    stubApi({ [VERIFY]: json(500, { code: "internal", message: "x" }) });
    visit("/auth/verify?token=tok-500");

    await expect(screen.findByRole("heading", { name: m.verify_failed_title() })).resolves.toBeDefined();
    expect(screen.queryByText(m.verify_invalid_body())).toBeNull();
  });
});
