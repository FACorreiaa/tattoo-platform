import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { MessagePage } from "@/features/public/MessagePage.tsx";
import { BackToStudio } from "@/features/studio/BackToStudio.tsx";
import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

import type { FormStudio, PublicBooking, PublicService } from "./bookingApi.ts";
import { serviceFacts } from "./bookingText.ts";

type PublicArtist = PublicBooking["artists"][number];

/** One service, which opens the form for it with the artist chosen. */
function ServiceLink({
  slug,
  service,
  artist,
}: {
  slug: string;
  service: PublicService;
  artist: PublicArtist;
}): ReactElement {
  const params = useMemo(() => ({ slug }), [slug]);
  const search = useMemo(() => ({ service: service.id, artist: artist.id }), [artist.id, service.id]);
  return (
    <li className="flex flex-col items-start gap-1">
      <Link
        to="/$slug/book"
        params={params}
        search={search}
        className={linkButtonStyles("secondary", "max-w-full shrink py-1 whitespace-normal")}
      >
        {service.name}
      </Link>
      <span className="text-base text-muted-foreground tabular-nums">{serviceFacts(service)}</span>
    </li>
  );
}

interface PickServiceProps {
  offer: PublicBooking;
  studio: FormStudio;
  artist: PublicArtist;
}

/** They came for an artist, from the studio's page: what they want from them comes first. */
function PickService({ offer, studio, artist }: PickServiceProps): ReactElement {
  const services = offer.services.filter(({ bookableOnline }) => bookableOnline);
  return (
    <MessagePage title={m.book_with({ artist: artist.displayName })} body={m.book_pick_service()}>
      <ul className="flex flex-col gap-4">
        {services.map((service) => (
          <ServiceLink key={service.id} slug={studio.slug} service={service} artist={artist} />
        ))}
      </ul>
      <BackToStudio studio={studio} />
    </MessagePage>
  );
}

export { PickService };
