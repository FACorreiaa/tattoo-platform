import type { ReactElement } from "react";
import { useRef } from "react";

import { useFocusOn } from "@/features/intake/useFocusOn.ts";
import { PublicFooter } from "@/features/visitor/PublicFooter.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { MAIN_ID } from "@/ui/mainId.ts";

import { BookingSent } from "./BookingSent.tsx";
import { useVisit, useVisitId } from "./bookingVisit.ts";
import { OpenForm } from "./OpenForm.tsx";
import type { BookingFormProps } from "./useBookingForm.ts";

/** The form on the frame of a studio's public pages, and what takes its place once the request is in. */
function BookingForm({ offer, studio, service, artistId }: BookingFormProps): ReactElement {
  const visitId = useVisitId(studio.slug, service.id);
  const { outcome, tries } = useVisit(visitId);
  const root = useRef<HTMLElement>(null);
  useDocumentTitle(m.book_document_title({ studio: studio.name }));
  // To what is wrong after a send, or to the confirmation's title.
  useFocusOn(root, String(tries), outcome.kind !== "sent");
  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <main
        ref={root}
        id={MAIN_ID}
        className="mx-auto w-full max-w-(--container-prose) flex-1 px-4 pt-8 sm:px-6 sm:pt-12"
      >
        {outcome.kind === "sent" ? (
          <BookingSent studio={studio} sent={outcome.sent} timeZone={offer.timeZone} />
        ) : (
          <OpenForm offer={offer} studio={studio} service={service} artistId={artistId} visitId={visitId} />
        )}
      </main>
      <PublicFooter slug={studio.slug} studio={studio.name} counted="booking_open" />
    </div>
  );
}

export { BookingForm };
