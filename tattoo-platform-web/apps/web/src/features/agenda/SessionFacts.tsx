import type { ReactElement } from "react";

import { formatCents } from "@/lib/euros.ts";
import { m } from "@/paraglide/messages.js";

import type { AgendaDays } from "./agendaDays.ts";
import type { Appointment } from "./agendaQueries.ts";
import { artistLabel } from "./artistForm.ts";
import { priceText, whenText } from "./sessionText.ts";

/** When, what for, who with and how much. */
function SessionFacts({ session, agenda }: { session: Appointment; agenda: AgendaDays }): ReactElement {
  const { artists, timeZone, today } = agenda;
  const artist = artists.find(({ userId }) => userId === session.artistId);
  const lines = [
    [m.session_when(), whenText(session, timeZone, today)],
    [m.session_service_label(), session.serviceName],
    [m.agenda_artist(), artist === undefined ? undefined : artistLabel(artist)],
    [m.session_price(), priceText(session)],
    [m.session_deposit(), session.depositCents === 0 ? undefined : formatCents(session.depositCents)],
  ] as const;
  return (
    <dl className="divide-y divide-border border-y border-border">
      {lines
        .filter(([, value]) => value !== undefined)
        .map(([label, value]) => (
          <div key={label} className="flex flex-col gap-1 py-3 sm:grid sm:grid-cols-3 sm:gap-6">
            <dt className="text-sm font-medium text-muted-foreground">{label}</dt>
            <dd className="text-base wrap-anywhere text-foreground sm:col-span-2">{value}</dd>
          </div>
        ))}
    </dl>
  );
}

export { SessionFacts };
