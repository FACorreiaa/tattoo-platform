import { AGENDA, OTHER, OWN } from "@/features/agenda/agendaFixtures.ts";
import { AgendaSettingsPage } from "@/features/agenda/AgendaSettingsPage.tsx";
import { ARTISTS, READ_AGENDA } from "@/features/agenda/settingsHarness.ts";
import { ConsoleLayout } from "@/features/session/ConsoleLayout.tsx";
import { renderNested } from "@/testing/renderRoutes.tsx";
import { sessionAs } from "@/testing/session.tsx";
import type { Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

const OK = 200;

/** Who is signed in at first: `OWN`. */
const { me: ME } = sessionAs("artist");

function Home(): undefined {
  return undefined;
}

/**
 * The settings of a studio with two artists inside the console itself, which asks `/me` who is signed in and brings
 * its own cache: clear `queryClient` afterwards.
 */
function openInConsole(routes: Routes): SeenRequest[] {
  const seen = stubApi({
    [ARTISTS]: json(OK, { items: [OWN, OTHER] }),
    [READ_AGENDA]: json(OK, AGENDA),
    ...routes,
  });
  renderNested(ConsoleLayout, Home, {
    more: { "/agenda/settings": AgendaSettingsPage },
    initial: "/app/agenda/settings",
  });
  return seen;
}

export { queryClient } from "@/features/session/queryClient.ts";
export { ME, openInConsole };
