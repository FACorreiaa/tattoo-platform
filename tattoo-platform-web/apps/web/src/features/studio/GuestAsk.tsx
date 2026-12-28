import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

/** The way to ask for a guest artist: for a time when they take bookings, and for a quote when they do not. */
function GuestAsk({
  slug,
  artistId,
  isBookable,
  name,
}: {
  slug: string;
  artistId: string;
  isBookable: boolean;
  /** The artist's. */
  name: string;
}): ReactElement {
  const params = useMemo(() => ({ slug }), [slug]);
  const search = useMemo(() => ({ artist: artistId }), [artistId]);
  return (
    <Link
      to={isBookable ? "/$slug/book" : "/$slug/intake"}
      params={params}
      search={search}
      aria-label={isBookable ? m.studio_guest_book_named({ artist: name }) : m.studio_guest_ask_named({ artist: name })}
      className={linkButtonStyles("ghost", "self-start")}
    >
      {isBookable ? m.offer_book() : m.intake_ask()}
    </Link>
  );
}

export { GuestAsk };
