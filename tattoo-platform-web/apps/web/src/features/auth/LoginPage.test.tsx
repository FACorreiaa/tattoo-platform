import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { setLocale } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { empty, json, stubApi } from "@/testing/stubApi.ts";

import { LoginPage } from "./LoginPage.tsx";

const REQUEST = "POST /auth/magic-link";

async function submit(email: string): Promise<void> {
  const field = await screen.findByLabelText(m.login_email_label());
  fireEvent.change(field, { target: { value: email } });
  fireEvent.click(screen.getByRole("button", { name: m.login_submit() }));
}

describe(LoginPage, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("asks for a link in the current locale, then says to check the email", async () => {
    expect.assertions(3);

    setLocale("es");
    const seen = stubApi({ [REQUEST]: empty(202) });
    renderRoutes({ "/login": LoginPage }, "/login");
    await submit("Demo@Estudio.test");

    await expect(screen.findByRole("heading", { name: m.login_sent_title() })).resolves.toBeDefined();
    expect(screen.getByText(m.login_sent_body({ email: "Demo@Estudio.test" }))).toBeDefined();
    expect(seen[0]?.body).toStrictEqual({ email: "Demo@Estudio.test", locale: "es" });
  });

  it("gives an unknown address exactly the same answer", async () => {
    expect.assertions(1);

    stubApi({ [REQUEST]: empty(202) });
    renderRoutes({ "/login": LoginPage }, "/login");
    await submit("ninguem@example.test");

    await expect(screen.findByText(m.login_sent_body({ email: "ninguem@example.test" }))).resolves.toBeDefined();
  });

  it("catches a malformed address before sending anything", async () => {
    expect.assertions(3);

    const seen = stubApi({ [REQUEST]: empty(202) });
    renderRoutes({ "/login": LoginPage }, "/login");
    await submit("ana@");

    await expect(screen.findByText(m.login_email_invalid())).resolves.toBeDefined();
    expect(screen.getByLabelText(m.login_email_label()).getAttribute("aria-invalid")).toBe("true");
    expect(seen).toHaveLength(0);
  });

  it("says the link could not be sent when the request fails", async () => {
    expect.assertions(2);

    vi.stubGlobal("fetch", () => Promise.reject(new TypeError("offline")));
    renderRoutes({ "/login": LoginPage }, "/login");
    await submit("demo@estudio.test");

    await expect(screen.findByText(m.login_send_failed())).resolves.toBeDefined();
    expect(screen.queryByRole("heading", { name: m.login_sent_title() })).toBeNull();
  });

  it("asks to wait a few minutes when this connection has asked too often", async () => {
    expect.assertions(3);

    stubApi({ [REQUEST]: json(429, { code: "too_many_requests", message: "x" }) });
    renderRoutes({ "/login": LoginPage }, "/login");
    await submit("demo@estudio.test");

    await expect(screen.findByText(m.login_too_many())).resolves.toBeDefined();
    expect(screen.queryByText(m.login_send_failed())).toBeNull();
    expect(screen.queryByRole("heading", { name: m.login_sent_title() })).toBeNull();
  });

  it("goes back to the form to use another address", async () => {
    expect.assertions(1);

    stubApi({ [REQUEST]: empty(202) });
    renderRoutes({ "/login": LoginPage }, "/login");
    await submit("demo@estudio.test");
    fireEvent.click(await screen.findByRole("button", { name: m.login_use_another_email() }));

    await expect(screen.findByLabelText(m.login_email_label())).resolves.toBeDefined();
  });
});
