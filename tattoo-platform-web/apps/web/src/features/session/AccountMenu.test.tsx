import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LocaleBoundary } from "@/features/i18n/LocaleBoundary.tsx";
import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";
import { m } from "@/paraglide/messages.js";
import { openMenu } from "@/testing/console.tsx";
import type { RenderedRoutes } from "@/testing/renderRoutes.tsx";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { empty, stubApi } from "@/testing/stubApi.ts";

import { AccountMenu } from "./AccountMenu.tsx";

const EMAIL = "ana@estudio.test";

function Page(): ReactElement {
  return (
    <LocaleBoundary>
      <AccountMenu email={EMAIL} />
    </LocaleBoundary>
  );
}

function open(routes: Routes = {}): RenderedRoutes {
  stubApi(routes);
  return renderRoutes({ "/app": Page, "/login": LocaleSwitcher }, "/app");
}

function trigger(): Promise<HTMLElement> {
  return screen.findByRole("button", { name: `${m.account_menu()} ${EMAIL}` });
}

async function choose(role: "menuitem" | "menuitemradio", name: string): Promise<void> {
  openMenu(await trigger());
  fireEvent.click(await screen.findByRole(role, { name }));
}

describe(AccountMenu, () => {
  // happy-dom reports an English browser, so start from a stored Português: choosing English is then a change.
  beforeEach(() => {
    localStorage.setItem("tp.locale", "pt-PT");
  });

  afterEach(() => {
    cleanup();
    localStorage.clear();
    vi.unstubAllGlobals();
  });

  it("offers the languages in their own names and the appearances, with the current ones checked", async () => {
    expect.assertions(2);

    open();
    openMenu(await trigger());
    const items = await screen.findAllByRole("menuitemradio");

    expect(items.map((item) => item.textContent)).toStrictEqual([
      "Português",
      "English",
      "Español",
      m.mode_light(),
      m.mode_dark(),
      m.mode_system(),
    ]);
    expect(
      items.filter((item) => item.getAttribute("aria-checked") === "true").map((item) => item.textContent),
    ).toStrictEqual(["Português", m.mode_system()]);
  });

  it("saves the appearance", async () => {
    expect.assertions(1);

    open();
    await choose("menuitemradio", m.mode_dark());

    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });

  it("changes the language and has the focus again after the page remounts", async () => {
    expect.assertions(2);

    open();
    const before = await trigger();
    await choose("menuitemradio", "English");

    await waitFor(() => {
      expect(document.activeElement?.textContent).toBe(`Account ${EMAIL}`);
    });

    expect(document.activeElement).not.toBe(before);
  });

  it("leaves no picker on a later page waiting to take the focus", async () => {
    expect.assertions(1);

    const { history } = open();
    await choose("menuitemradio", "English");
    await screen.findByRole("button", { name: `Account ${EMAIL}` });
    history.push("/login");
    const picker = await screen.findByRole("combobox");

    expect(document.activeElement).not.toBe(picker);
  });

  it("signs out", async () => {
    expect.hasAssertions();

    const { pathname } = open({ "POST /auth/logout": empty() });
    await choose("menuitem", m.session_sign_out());

    await waitFor(() => {
      expect(pathname()).toBe("/login");
    });
  });

  it("says so beside the button when signing out fails, after the menu has closed", async () => {
    expect.assertions(2);

    const { pathname } = open({ "POST /auth/logout": empty(500) });
    await choose("menuitem", m.session_sign_out());
    const alert = await screen.findByRole("alert");

    expect(alert.textContent).toContain(m.session_sign_out_failed());
    expect(pathname()).toBe("/app");
  });
});
