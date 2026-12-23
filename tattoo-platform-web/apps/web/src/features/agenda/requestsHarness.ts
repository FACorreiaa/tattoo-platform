import { screen, within } from "@testing-library/react";

import type { Handler, Routes } from "@/testing/stubApi.ts";

import type { SessionPatch } from "./agendaFixtures.ts";
import { agenda, session } from "./agendaFixtures.ts";
import { READ_AGENDA } from "./agendaPagesHarness.ts";
import type { Agenda, Appointment } from "./agendaQueries.ts";

const INES = "Inês Prado";
/** The client record that a confirmed request goes to. */
const RECORD = { id: "00000000-0000-4000-8000-000000000042", name: INES };

/** Asked for the next day; at `pinClock`'s now the studio has 5 h 20 min left to answer. */
const ASKED = {
  client: undefined,
  contact: { name: INES, phone: "+351912345678", email: "ines@example.test" },
  clientNote: "É no antebraço.",
  status: "requested",
  startsAt: "2027-01-05T10:00:00Z",
  endsAt: "2027-01-05T11:00:00Z",
  expiresAt: "2027-01-04T14:20:00Z",
} as const satisfies SessionPatch;
const CONFIRMED = { ...ASKED, client: RECORD, status: "confirmed", expiresAt: undefined, revision: 2 } as const;
const DECLINED = { ...ASKED, status: "declined", expiresAt: undefined, revision: 2 } as const;

/** Another request, of someone with only a phone. */
const TOMAS = {
  ...ASKED,
  id: "60000000-0000-4000-8000-000000000002",
  contact: { name: "Tomás Rego", phone: "+351961112223" },
  clientNote: undefined,
  contactByHand: true,
} as const satisfies SessionPatch;

/** The agenda with these requests, less those that `answered` holds by the time it is read. */
function requesting(
  requests: readonly SessionPatch[],
  answered: ReadonlySet<string>,
  patch: Partial<Agenda> = {},
): Routes {
  const all = requests.map((request): Appointment => session(request));
  const read: Handler = () => {
    const open = all.filter(({ id }) => !answered.has(id));
    return Response.json(agenda({ requests: open, ...patch }));
  };
  return { [READ_AGENDA]: read };
}

/** The section of requests; null when there is none. */
function requestList(title: string): HTMLElement | null {
  return screen.queryByRole("region", { name: title });
}

/** Who asks, in order. */
function askers(section: HTMLElement): (string | undefined)[] {
  return within(section)
    .queryAllByRole("listitem")
    .map((row) => within(row).getAllByRole("link")[0]?.textContent);
}

export { ASKED, askers, CONFIRMED, DECLINED, INES, RECORD, requesting, requestList, TOMAS };
