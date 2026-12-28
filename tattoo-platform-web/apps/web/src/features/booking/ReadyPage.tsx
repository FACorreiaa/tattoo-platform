import type { ReactElement } from "react";

import { MessagePage } from "@/features/public/MessagePage.tsx";
import { BackToStudio } from "@/features/studio/BackToStudio.tsx";
import { m } from "@/paraglide/messages.js";

import type { FormAnswer, FormStudio } from "./bookingApi.ts";
import { BookingForm } from "./BookingForm.tsx";
import { takesBookings } from "./bookingText.ts";
import { PickService } from "./PickService.tsx";
import { QuoteLink } from "./QuoteLink.tsx";

/** Nothing to book here, and the two ways on: a quote, or the studio's page. */
function NothingToBook({ studio, title, body }: { studio: FormStudio; title: string; body: string }): ReactElement {
  return (
    <MessagePage title={title} body={body}>
      <div className="flex flex-col items-start gap-4">
        <QuoteLink slug={studio.slug} />
        <BackToStudio studio={studio} />
      </div>
    </MessagePage>
  );
}

interface ReadyPageProps {
  answer: Extract<FormAnswer, { kind: "ready" }>;
  /** The service in the address, which may be none or anything. */
  serviceId: string | undefined;
  /** The artist in the address, likewise. */
  artistId: string | undefined;
}

/** The form for the service in the address, or why there is none. */
function ReadyPage({ answer: { offer, studio }, serviceId, artistId }: ReadyPageProps): ReactElement {
  if (!takesBookings(offer)) {
    return (
      <NothingToBook studio={studio} title={m.book_closed_title({ studio: studio.name })} body={m.book_closed_body()} />
    );
  }
  const artist = offer.artists.find(({ id }) => id === artistId);
  if (serviceId === undefined && artist !== undefined) {
    return <PickService offer={offer} studio={studio} artist={artist} />;
  }
  const service = offer.services.find(({ id, bookableOnline }) => id === serviceId && bookableOnline);
  if (service === undefined) {
    return <NothingToBook studio={studio} title={m.book_service_gone_title()} body={m.book_service_gone_body()} />;
  }
  return <BookingForm offer={offer} studio={studio} service={service} artistId={artist?.id} />;
}

export { ReadyPage };
