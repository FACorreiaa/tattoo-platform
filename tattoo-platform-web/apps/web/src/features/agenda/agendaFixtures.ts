// `displayName` and `note` are `null` in the API's own answers.
/* oxlint-disable unicorn/no-null */
import type { CalendarConnection } from "@/features/integrations/calendarQueries.ts";

import type { Agenda, AgendaArtist, Appointment, BusyBlock } from "./agendaQueries.ts";
import type { Policies } from "./policyQueries.ts";
import type { Service } from "./serviceQueries.ts";
import type { AgendaSettings } from "./settingsQueries.ts";

const FLASH: Service = {
  id: "30000000-0000-4000-8000-000000000001",
  name: "Flash pequeno",
  description: "Um desenho do livro.",
  priceCents: 8000,
  priceFrom: false,
  durationMinutes: 60,
  depositCents: 2050,
  bookableOnline: true,
  archived: false,
};

const LONG: Service = {
  id: "30000000-0000-4000-8000-000000000002",
  name: "Sessão longa",
  description: "",
  priceCents: 45_000,
  priceFrom: true,
  durationMinutes: 150,
  depositCents: 0,
  bookableOnline: false,
  archived: false,
};

const OLD: Service = {
  ...LONG,
  id: "30000000-0000-4000-8000-000000000003",
  name: "Retoque antigo",
  bookableOnline: true,
  archived: true,
};

/** The signed-in user of `testing/session.tsx`. */
const OWN: AgendaArtist = {
  userId: "40000000-0000-4000-8000-000000000001",
  email: "a@b.test",
  displayName: "Leonor Vaz",
  bookableOnline: true,
  rules: [
    { weekday: 2, startMin: 600, endMin: 780 },
    { weekday: 2, startMin: 840, endMin: 1140 },
    { weekday: 6, startMin: 1080, endMin: 1440 },
  ],
};

/** Not set up yet: no public name and no hours. */
const OTHER: AgendaArtist = {
  userId: "40000000-0000-4000-8000-000000000002",
  email: "rui@b.test",
  displayName: null,
  bookableOnline: false,
  rules: [],
};

const HOLIDAY: BusyBlock = {
  id: "50000000-0000-4000-8000-000000000001",
  artistId: OWN.userId,
  startsAt: "2027-01-11T10:00:00Z",
  endsAt: "2027-01-11T12:30:00Z",
  source: "manual",
  note: "Dentista",
};

const FROM_CALENDAR: BusyBlock = {
  ...HOLIDAY,
  id: "50000000-0000-4000-8000-000000000002",
  source: "google",
  note: null,
};

const SETTINGS: AgendaSettings = { bookingEnabled: true, minNoticeHours: 24, horizonDays: 60 };

const POLICIES: Policies = {
  version: 3,
  deposit: "O sinal reserva a hora.",
  cancellation: "",
  minAge: 18,
  preCare: "",
  aftercare: "Lava com água morna.",
};

const READ_CALENDAR = "GET /agenda/calendar";

/** The answer in a studio with no calendar to connect to. */
const CALENDAR_OFF: CalendarConnection = {
  status: "off",
  canWrite: false,
  canReadBusy: false,
  calendarReady: false,
  unreadable: [],
};

/** What a session has instead; undefined takes a field away, as it is not in the JSON. */
type SessionPatch = { [Field in keyof Appointment]?: Appointment[Field] | undefined };

/** Monday 4 January 2027 from 11:00 to 12:00 in the studio, an hour after `pinClock`'s now. */
function session(patch: SessionPatch = {}): Appointment {
  const all: SessionPatch = {
    id: "60000000-0000-4000-8000-000000000001",
    artistId: OWN.userId,
    client: { id: "00000000-0000-4000-8000-000000000009", name: "Rita Visitante" },
    serviceId: FLASH.id,
    serviceName: FLASH.name,
    priceCents: 8000,
    priceFrom: false,
    depositCents: 2000,
    depositPaid: false,
    startsAt: "2027-01-04T10:00:00Z",
    endsAt: "2027-01-04T11:00:00Z",
    status: "confirmed",
    conflict: false,
    revision: 1,
    contactByHand: false,
    ...patch,
  };
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the fields above are all there unless a test took one away
  return all as Appointment;
}

/** The studio is an hour ahead of UTC in January. */
const AGENDA = {
  timeZone: "Europe/Madrid",
  artists: [],
  appointments: [],
  busy: [HOLIDAY, FROM_CALENDAR],
  requests: [],
  needsOutcome: [],
  remindersToSend: 0,
};

/** An answer of `GET /agenda` with nothing in it but `patch`, for a studio with one artist. */
function agenda(patch: Partial<Agenda> = {}): Agenda {
  return { ...AGENDA, artists: [OWN], busy: [], ...patch };
}

export type { SessionPatch };
export {
  AGENDA,
  agenda,
  CALENDAR_OFF,
  FLASH,
  FROM_CALENDAR,
  HOLIDAY,
  LONG,
  OLD,
  OTHER,
  OWN,
  POLICIES,
  READ_CALENDAR,
  session,
  SETTINGS,
};
