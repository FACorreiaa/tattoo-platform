import type { ReactElement } from "react";

import { formatCents } from "@/lib/euros.ts";
import { m } from "@/paraglide/messages.js";

import type { PublicAppointment } from "./appointmentApi.ts";
import { sessionTime, zoneNote } from "./bookingText.ts";
import { Fact, Facts } from "./Facts.tsx";
import { LatePolicies } from "./LatePolicies.tsx";

/** The sessions that still stand: only then do a deposit that is not paid and the policies mean anything. */
const STANDING: ReadonlySet<PublicAppointment["status"]> = new Set(["requested", "confirmed"]);

function depositText({ status, depositCents, depositPaid }: PublicAppointment): string | undefined {
  const amount = formatCents(depositCents);
  if (depositCents === 0 || (!depositPaid && !STANDING.has(status))) {
    return undefined;
  }
  if (depositPaid) {
    return m.manage_deposit_paid({ amount });
  }
  // Nobody has asked for the deposit of a request yet.
  return status === "requested" ? amount : m.manage_deposit_unpaid({ amount });
}

interface SessionFactsProps {
  appointment: PublicAppointment;
  /** It was held, or its time has passed. */
  hasEnded: boolean;
}

/** The session behind a private link. Its client is never named: whoever has the link sees this. */
function SessionFacts({ appointment, hasEnded }: SessionFactsProps): ReactElement {
  const { serviceName, artistName, timeZone, status, policies } = appointment;
  const zone = zoneNote(timeZone);
  const aftercare = hasEnded ? (policies?.aftercare ?? "") : "";
  return (
    <>
      <div className="flex flex-col gap-3">
        <Facts>
          <Fact name={m.book_service()}>{serviceName}</Fact>
          <Fact name={m.book_artist()}>{artistName}</Fact>
          <Fact name={m.book_when()}>{sessionTime(appointment)}</Fact>
          <Fact name={m.policy_deposit()}>{depositText(appointment)}</Fact>
        </Facts>
        {zone === undefined ? undefined : <p className="text-base text-muted-foreground">{zone}</p>}
      </div>
      {aftercare === "" ? undefined : (
        <section className="flex max-w-(--container-prose) flex-col gap-3">
          <h2 className="text-xl font-semibold">{m.policy_aftercare()}</h2>
          <p className="text-base wrap-anywhere whitespace-pre-line">{aftercare}</p>
        </section>
      )}
      {STANDING.has(status) ? <LatePolicies policies={policies} /> : undefined}
    </>
  );
}

export { SessionFacts };
