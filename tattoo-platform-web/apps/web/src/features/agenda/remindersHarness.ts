import { cleanup, screen, waitFor } from "@testing-library/react";
import { expect, vi } from "vite-plus/test";

import { restoreHostZone, setHostZone } from "@/testing/hostZone.ts";
import type { Handler, Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json } from "@/testing/stubApi.ts";

import { agenda } from "./agendaFixtures.ts";
import { openAgenda, READ_AGENDA } from "./agendaPagesHarness.ts";
import type { Agenda } from "./agendaQueries.ts";
import type { Reminder } from "./reminderQueries.ts";
import { WHATSAPP } from "./sessionHarness.ts";
import { NOW } from "./settingsHarness.ts";

const OK = 200;
const NO_CONTENT = 204;
const READ_QUEUE = "GET /agenda/reminders";
/** The agenda with its queue open. */
const OPEN = "/app/agenda?reminders=open";

/** Of the day after `pinClock`'s now, at 17:00 in the studio, an hour ahead of UTC. */
const VASCO: Reminder = {
  id: "70000000-0000-4000-8000-000000000001",
  kind: "h24",
  appointmentId: "60000000-0000-4000-8000-000000000011",
  artistId: "40000000-0000-4000-8000-000000000001",
  clientName: "Vasco Antunes",
  phone: "+351912345678",
  serviceName: "Flash pequeno",
  startsAt: "2027-01-05T16:00:00Z",
  endsAt: "2027-01-05T17:00:00Z",
};
/** With no phone either. */
const NOA: Reminder = {
  id: "70000000-0000-4000-8000-000000000002",
  kind: "h48",
  appointmentId: "60000000-0000-4000-8000-000000000012",
  artistId: VASCO.artistId,
  clientName: "Noa Lima",
  serviceName: "Sessão longa",
  startsAt: "2027-01-06T10:00:00Z",
  endsAt: "2027-01-06T12:30:00Z",
};
/** Of a session the day before. */
const ZE: Reminder = {
  ...VASCO,
  id: "70000000-0000-4000-8000-000000000003",
  kind: "aftercare",
  clientName: "Zé Brito",
  startsAt: "2027-01-03T10:00:00Z",
  endsAt: "2027-01-03T11:00:00Z",
};

/** A request that expired, from someone who gave only their Instagram. */
const BIA: Reminder = {
  id: "70000000-0000-4000-8000-000000000004",
  kind: "expired",
  appointmentId: "60000000-0000-4000-8000-000000000014",
  artistId: VASCO.artistId,
  clientName: "Bia Reis",
  instagram: "bia.reis",
  serviceName: "Flash pequeno",
  startsAt: "2027-01-05T10:00:00Z",
  endsAt: "2027-01-05T11:00:00Z",
};

const TEXT = "Olá, Vasco. Demo lembra-te da tua sessão.";
const PREPARED = json(OK, { text: TEXT, whatsappUrl: WHATSAPP });

function refuse(status: number, code: string): Handler {
  return json(status, { code, message: "x" });
}

function prepare({ id }: Reminder): string {
  return `POST /agenda/reminders/${id}/message`;
}

function mark({ id }: Reminder): string {
  return `PUT /agenda/reminders/${id}`;
}

/**
 * A studio with these to send, as the API answers: one that was marked is neither in the queue nor in the agenda's
 * count. Each can be prepared and marked.
 */
function toSend(all: readonly Reminder[], patch: Partial<Agenda> = {}, left = new Set<string>()): Routes {
  const waiting = (): Reminder[] => all.filter(({ id }) => !left.has(id));
  return {
    [READ_AGENDA]: () => Response.json(agenda({ remindersToSend: waiting().length, ...patch })),
    [READ_QUEUE]: () => Response.json({ timeZone: "Europe/Madrid", reminders: waiting() }),
    ...Object.fromEntries(
      all.flatMap((each) => [
        [prepare(each), PREPARED],
        [
          mark(each),
          (): Response => {
            left.add(each.id);
            return new Response(undefined, { status: NO_CONTENT });
          },
        ],
      ]),
    ),
  };
}

/** Opens the agenda with `routes`, with the queue's own chunk here already: how long it takes is not what is tested. */
async function openReminders(routes: Routes, path = OPEN): Promise<ReturnType<typeof openAgenda>> {
  await import("./ReminderQueue.tsx");
  return openAgenda(path, { routes });
}

/** The card of whoever is called `name`, once it is there. */
async function card(name: string): Promise<HTMLElement> {
  const found = await screen.findByRole("article", { name });
  return found;
}

/** Waits until the heading `name` has the focus. */
async function expectFocusOn(name: string): Promise<void> {
  await waitFor(() => {
    expect(document.activeElement).toBe(screen.getByRole("heading", { name }));
  });
}

/** Someone in New York, whose studio is in Madrid. Time stands still, but for `wait`. */
function setUp(): void {
  vi.useFakeTimers({ toFake: ["Date", "performance"], now: NOW });
  setHostZone("America/New_York");
}

/** Lets `ms` go by at once; half a second is when a card that took another's place listens. */
function wait(ms = 500): void {
  vi.advanceTimersByTime(ms);
}

function tearDown(): void {
  cleanup();
  restoreHostZone();
  vi.useRealTimers();
  vi.unstubAllGlobals();
}

/** How often `key` was asked for. */
function times(seen: readonly SeenRequest[], key: string): number {
  return seen.filter((request) => request.key === key).length;
}

export {
  BIA,
  card,
  expectFocusOn,
  mark,
  NOA,
  OPEN,
  openReminders,
  prepare,
  PREPARED,
  READ_QUEUE,
  refuse,
  setUp,
  tearDown,
  TEXT,
  times,
  toSend,
  VASCO,
  wait,
  ZE,
};
