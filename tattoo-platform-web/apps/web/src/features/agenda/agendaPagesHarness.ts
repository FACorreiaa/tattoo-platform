import type { ReactElement } from "react";
import { createElement } from "react";

import type { MemberRole } from "@/lib/members.ts";
import type { RenderedRoutes } from "@/testing/renderRoutes.tsx";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { asMember } from "@/testing/session.tsx";
import type { Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { AGENDA, OTHER, OWN } from "./agendaFixtures.ts";
import { AgendaPage } from "./AgendaPage.tsx";
import type { Agenda } from "./agendaQueries.ts";
import { TodaySessions } from "./TodaySessions.tsx";

const OK = 200;
const SERVER_ERROR = 500;
const READ_AGENDA = "GET /agenda";

interface OpenPage extends RenderedRoutes {
  seen: SeenRequest[];
}

interface OpenOptions {
  role?: MemberRole;
  routes?: Routes;
}

/** An answer of `GET /agenda` with nothing in it but `patch`, for a studio with one artist. */
function agenda(patch: Partial<Agenda> = {}): Agenda {
  return { ...AGENDA, artists: [OWN], busy: [], ...patch };
}

const TWO_ARTISTS = { artists: [OWN, OTHER] };

/** `GET /agenda` answering that. */
function answering(patch: Partial<Agenda>): Routes {
  return { [READ_AGENDA]: json(OK, agenda(patch)) };
}

/** The home's part of the agenda, alone. */
function today(): ReactElement {
  return createElement(TodaySessions, { studioSlug: "demo" });
}

/** The agenda's pages, opened at `path` signed in as `role`. A route in `routes` replaces the default answer. */
function openAgenda(path: string, { role = "owner", routes = {} }: OpenOptions = {}): OpenPage {
  const seen = stubApi({ [READ_AGENDA]: json(OK, agenda()), "GET /me": json(SERVER_ERROR, {}), ...routes });
  const pages = renderRoutes({ "/app": asMember(role, today), "/app/agenda": asMember(role, AgendaPage) }, path);
  return { ...pages, seen };
}

export { agenda, answering, openAgenda, READ_AGENDA, TWO_ARTISTS };
