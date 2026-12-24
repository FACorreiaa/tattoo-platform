import type { ReactElement } from "react";

import { ContactNotice } from "@/features/intake/ContactNotice.tsx";
import { formatCents } from "@/lib/euros.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { FormStudio, PublicBooking, PublicService } from "./bookingApi.ts";
import { priceText, sessionTime } from "./bookingText.ts";
import { Fact, Facts } from "./Facts.tsx";
import { Policies } from "./Policies.tsx";

const MINUTE_MS = 60_000;

interface BookingSummaryProps {
  offer: PublicBooking;
  studio: FormStudio;
  service: PublicService;
  artistId: string;
  startsAt: string;
  /** Why the last send did not go through, when that is about no single answer. */
  problem: string | undefined;
  isSending: boolean;
}

function endOf(startsAt: string, minutes: number): string {
  return new Date(Date.parse(startsAt) + minutes * MINUTE_MS).toISOString();
}

/** What is about to be asked for, what it costs and the studio's policies, and the button that asks. */
function BookingSummary(props: BookingSummaryProps): ReactElement {
  const { offer, studio, service, artistId, startsAt, problem, isSending } = props;
  const { timeZone, artists, policies } = offer;
  const { name, durationMinutes, depositCents } = service;
  const endsAt = startsAt === "" ? "" : endOf(startsAt, durationMinutes);
  return (
    <section aria-labelledby="book-summary" className="flex flex-col gap-6">
      <h2 id="book-summary" className="text-xl font-semibold">
        {m.book_summary_title()}
      </h2>
      <Facts>
        <Fact name={m.book_service()}>{name}</Fact>
        <Fact name={m.book_artist()}>{artists.find(({ id }) => id === artistId)?.displayName}</Fact>
        <Fact name={m.book_when()}>
          {startsAt === "" ? m.book_when_missing() : sessionTime({ startsAt, endsAt, timeZone })}
        </Fact>
        <Fact name={m.book_price()}>{priceText(service)}</Fact>
        <Fact name={m.policy_deposit()}>
          {depositCents === 0 ? undefined : m.book_deposit_note({ amount: formatCents(depositCents) })}
        </Fact>
      </Facts>
      <Policies policies={policies} isOpenAtFirst />
      <p className="text-base">{m.book_request_note()}</p>
      <ContactNotice studioName={studio.name} privacyText={studio.privacyText} />
      {problem === undefined ? undefined : (
        <div data-needs-answer="" tabIndex={-1}>
          <ErrorNote>{problem}</ErrorNote>
        </div>
      )}
      <Button type="submit" variant="primary" className="self-start" isPending={isSending}>
        {m.book_submit()}
      </Button>
    </section>
  );
}

export { BookingSummary };
