import type { ReactElement } from "react";
import { createElement } from "react";

import { setLocale } from "@/features/i18n/locale.ts";
import type { RenderedRoutes } from "@/testing/renderRoutes.tsx";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { asMember } from "@/testing/session.tsx";
import type { Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { agenda, CALENDAR_OFF, FLASH, LONG, OLD, OTHER, OWN, READ_CALENDAR, session } from "./agendaFixtures.ts";
import { AgendaPage } from "./AgendaPage.tsx";
import { NewSessionPage } from "./NewSessionPage.tsx";
import { SessionPage } from "./SessionPage.tsx";
import { TodaySessions } from "./TodaySessions.tsx";

const OK = 200;
const SERVER_ERROR = 500;
const READ_AGENDA = "GET /agenda";

interface OpenPage extends RenderedRoutes {
  seen: SeenRequest[];
}

interface OpenOptions {
  role?: Parameters<typeof asMember>[0];
  routes?: Routes;
}

const READ_SERVICES = "GET /agenda/services";
const BOOK = "POST /agenda/appointments";
const READ_SESSION = `GET /agenda/appointments/${session().id}`;
const READ_FORM = `GET /agenda/appointments/${session().id}/form`;
const UPDATE = `PATCH /agenda/appointments/${session().id}`;
const MOVE = `POST /agenda/appointments/${session().id}/move`;
const CANCEL = `POST /agenda/appointments/${session().id}/cancel`;
const OUTCOME = `POST /agenda/appointments/${session().id}/outcome`;
const CONFIRM = `POST /agenda/appointments/${session().id}/confirm`;
const DECLINE = `POST /agenda/appointments/${session().id}/decline`;
const MESSAGE = `POST /agenda/appointments/${session().id}/message`;
const SESSION_PATH = `/app/agenda/${session().id}`;

const TWO_ARTISTS = { artists: [OWN, OTHER] };

/** `GET /agenda` answering that. */
function answering(patch: Parameters<typeof agenda>[0]): Routes {
  return { [READ_AGENDA]: json(OK, agenda(patch)) };
}

/** The home's part of the agenda, alone. */
function today(): ReactElement {
  return createElement(TodaySessions, { studioSlug: "demo" });
}

function sessionPage(): ReactElement {
  return createElement(SessionPage, { appointmentId: session().id });
}

/** `GET` of the session answering `session(patch)`. */
function reading(patch: Parameters<typeof session>[0] = {}): Routes {
  return { [READ_SESSION]: json(OK, session(patch)) };
}

/** The agenda's pages, opened at `path` signed in as `role`. A route in `routes` replaces the default answer. */
function openAgenda(path: string, { role = "owner", routes = {} }: OpenOptions = {}): OpenPage {
  // The tests read dates, prices and hours as pt-PT writes them.
  setLocale("pt-PT");
  const seen = stubApi({
    [READ_AGENDA]: json(OK, agenda()),
    [READ_SERVICES]: json(OK, { items: [FLASH, LONG, OLD] }),
    [READ_CALENDAR]: json(OK, CALENDAR_OFF),
    [READ_FORM]: json(OK, {}),
    ...reading(),
    "GET /me": json(SERVER_ERROR, {}),
    ...routes,
  });
  const pages = renderRoutes(
    {
      "/app": asMember(role, today),
      "/app/agenda": asMember(role, AgendaPage),
      "/app/agenda/new": asMember(role, NewSessionPage),
      "/app/agenda/$appointmentId": asMember(role, sessionPage),
    },
    path,
  );
  return { ...pages, seen };
}

export {
  answering,
  BOOK,
  CANCEL,
  CONFIRM,
  DECLINE,
  MESSAGE,
  MOVE,
  openAgenda,
  OUTCOME,
  READ_AGENDA,
  READ_FORM,
  READ_SERVICES,
  READ_SESSION,
  reading,
  SESSION_PATH,
  TWO_ARTISTS,
  UPDATE,
};
