import { screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { ActiveSessionContext } from "@/features/session/activeSession.ts";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { CATALOGUE, sessionAs, STYLE_GROUP } from "./stylesFixtures.ts";
import { StylesPage } from "./StylesPage.tsx";
import type { Style } from "./stylesQueries.ts";

const LIST = "GET /style-groups";
const OK = 200;

/** The "Etiquetas" page for `role`, over a stubbed API that lists the fixture's catalogue. */
function show(role: Parameters<typeof sessionAs>[0], routes: Routes = {}): ReturnType<typeof stubApi> {
  const seen = stubApi({ [LIST]: json(OK, CATALOGUE), ...routes });
  function Page(): ReactElement {
    const session = useMemo(() => sessionAs(role), []);
    return (
      <ActiveSessionContext value={session}>
        <StylesPage />
      </ActiveSessionContext>
    );
  }
  renderRoutes({ "/app/styles": Page }, "/app/styles");
  return seen;
}

/** The catalogue with these values in the first group. */
function withStyles(values: Style[]): unknown {
  return { ...CATALOGUE, items: [{ ...STYLE_GROUP, values }, ...CATALOGUE.items.slice(1)] };
}

/** A group's section, or "Sem grupo"'s, by its heading. */
async function section(name: string): Promise<HTMLElement> {
  const region = await screen.findByRole("region", { name });
  return region;
}

/** The names in the first group's list, top to bottom. */
async function activeNames(): Promise<(string | null)[]> {
  const list = await screen.findByRole("list", { name: STYLE_GROUP.name });
  return Array.from(list.querySelectorAll('[data-testid="style-name"]'), (name) => name.textContent);
}

/** The requests sent with `method`, with their bodies. */
function sent(seen: ReturnType<typeof stubApi>, method: string): { key: string; body: unknown }[] {
  return seen.filter(({ key }) => key.startsWith(method)).map(({ key, body }) => ({ key, body }));
}

export { activeNames, LIST, section, sent, show, withStyles };
