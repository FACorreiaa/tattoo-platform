import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";

import { ConsoleNav } from "./ConsoleNav.tsx";

describe(ConsoleNav, () => {
  afterEach(cleanup);

  it.each(["/app", "/app?q=ana"])("marks Clientes as the current page at %s", async (path) => {
    expect.assertions(1);

    renderRoutes({ "/app": ConsoleNav }, path);
    const link = await screen.findByRole("link", { name: m.nav_clients() });

    expect(link.getAttribute("aria-current")).toBe("page");
  });
});
