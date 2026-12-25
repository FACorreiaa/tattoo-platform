import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useEffect, useMemo, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

import type { PublicBooking, PublicService } from "./bookingApi.ts";
import { serviceFacts, takesBookings } from "./bookingText.ts";
import { getOffer } from "./getOffer.ts";
import { Policies } from "./Policies.tsx";

const ACTION = linkButtonStyles("ghost", "shrink-0");

/** "Marcar", for a service that can be booked now. */
function BookLink({ slug, service: { id, name } }: { slug: string; service: PublicService }): ReactElement {
  const params = useMemo(() => ({ slug }), [slug]);
  const search = useMemo(() => ({ service: id }), [id]);
  return (
    <Link
      to="/$slug/book"
      params={params}
      search={search}
      aria-label={m.offer_book_named({ service: name })}
      className={ACTION}
    >
      {m.offer_book()}
    </Link>
  );
}

/** "Pedir orçamento", for one that the studio prices or times first. */
function QuoteLink({ slug, service: { name } }: { slug: string; service: PublicService }): ReactElement {
  const params = useMemo(() => ({ slug }), [slug]);
  return (
    <Link to="/$slug/intake" params={params} aria-label={m.offer_ask_named({ service: name })} className={ACTION}>
      {m.intake_ask()}
    </Link>
  );
}

function ServiceRow({
  slug,
  service,
  canBook,
}: {
  slug: string;
  service: PublicService;
  canBook: boolean;
}): ReactElement {
  const Action = canBook && service.bookableOnline ? BookLink : QuoteLink;
  return (
    <li className="flex flex-col items-start gap-4 border-b border-border py-6 sm:flex-row sm:items-center">
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <h3 className="text-lg font-semibold wrap-anywhere">{service.name}</h3>
        <p className="text-base text-muted-foreground tabular-nums">{serviceFacts(service)}</p>
        {service.description === "" ? undefined : (
          <p className="max-w-(--container-prose) text-base wrap-anywhere whitespace-pre-line">{service.description}</p>
        )}
      </div>
      <Action slug={slug} service={service} />
    </li>
  );
}

/**
 * What a studio sells and its policies, on its page. Asked for after the page has painted. The page is whole without
 * it, so a studio with nothing to show, or an answer that does not come, adds nothing.
 */
function Offer({
  slug,
  onServices,
}: {
  slug: string;
  /** Told whether there are services to show, once that is known; the same function from one render to the next. */
  onServices?: ((hasServices: boolean) => void) | undefined;
}): ReactElement | undefined {
  const [answer, setAnswer] = useState<{ slug: string; offer: PublicBooking | undefined }>();
  useEffect(() => {
    let live = true;
    const load = async (): Promise<void> => {
      const offer = await getOffer(slug);
      if (live) {
        setAnswer({ slug, offer });
        onServices?.((offer?.services.length ?? 0) > 0);
      }
    };
    void load();
    return () => {
      live = false;
    };
  }, [slug, onServices]);
  // An answer for another studio (the page changed under the component) is not this one's.
  const offer = answer?.slug === slug ? answer.offer : undefined;
  if (offer === undefined || (offer.services.length === 0 && offer.policies === undefined)) {
    return undefined;
  }
  const canBook = takesBookings(offer);
  return (
    <div className="mx-auto flex w-full max-w-page flex-col gap-12 px-4 pt-16 sm:px-6">
      {offer.services.length === 0 ? undefined : (
        <section aria-labelledby="studio-services" className="flex flex-col gap-4">
          <h2 id="studio-services" className="font-serif text-3xl font-medium tracking-display">
            {m.offer_title()}
          </h2>
          <ul className="border-t border-border">
            {offer.services.map((service) => (
              <ServiceRow key={service.id} slug={slug} service={service} canBook={canBook} />
            ))}
          </ul>
        </section>
      )}
      <Policies policies={offer.policies} hasAftercare />
    </div>
  );
}

export { Offer };
