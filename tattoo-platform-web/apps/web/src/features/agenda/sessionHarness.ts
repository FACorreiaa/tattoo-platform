import { fireEvent, screen } from "@testing-library/react";

import type { RenderedRoutes } from "@/testing/renderRoutes.tsx";
import type { Handler, Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json, onceThen } from "@/testing/stubApi.ts";

import { session } from "./agendaFixtures.ts";
import { openAgenda, READ_SESSION, SESSION_PATH } from "./agendaPagesHarness.ts";

const OK = 200;
const CONFLICT = 409;
const SERVER_ERROR = 500;
/** A session that is over at `pinClock`'s now: 08:00 to 09:00 that day, in the studio. */
const OVER = { startsAt: "2027-01-04T07:00:00Z", endsAt: "2027-01-04T08:00:00Z" };
const WHATSAPP = "https://wa.me/351912345678?text=Ola";

type Patch = Parameters<typeof session>[0];

/**
 * A session that changes as the API's would: the read answers `before` until a write in `writes` was answered, and
 * then `after`. Only the read has the WhatsApp link.
 */
function changing(before: Patch, after: Patch, writes: Readonly<Record<string, unknown>>): Routes {
  let current = before;
  const answers = Object.entries(writes).map(([key, body]): [string, Handler] => [
    key,
    () => {
      current = after;
      return Response.json(body);
    },
  ]);
  return {
    [READ_SESSION]: () => Response.json(session({ whatsappUrl: WHATSAPP, ...current })),
    ...Object.fromEntries(answers),
  };
}

/** `routes`, whose `key` fails the first time. */
function failingOnce(routes: Routes, key: string): Routes {
  const after = routes[key];
  return after === undefined ? routes : { ...routes, [key]: onceThen(json(SERVER_ERROR, {}), after) };
}

/** Opens the session's page with `routes`, once the session is there. */
async function openSession(routes: Routes): Promise<RenderedRoutes & { seen: SeenRequest[] }> {
  const page = openAgenda(SESSION_PATH, { routes });
  await screen.findByRole("heading", { level: 1 });
  return page;
}

/** The names of the page's buttons, in order. */
function buttons(): string[] {
  return screen.queryAllByRole("button").map(({ textContent }) => textContent);
}

function typeField(label: string, value: string): void {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

function refusal(code: string): Handler {
  return json(CONFLICT, { code, message: "" });
}

function saved(patch: Patch): Handler {
  return json(OK, session(patch));
}

export { buttons, changing, failingOnce, openSession, OVER, refusal, saved, typeField, WHATSAPP };
