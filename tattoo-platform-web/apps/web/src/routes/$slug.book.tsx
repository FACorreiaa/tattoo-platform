import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { BookPage } from "@/features/booking/BookPage.tsx";

const bookRoute = getRouteApi("/$slug/book");

function Book(): ReactElement {
  const { slug } = bookRoute.useParams();
  const { service, artist } = bookRoute.useSearch();
  return <BookPage key={`${slug}/${service ?? ""}`} slug={slug} serviceId={service} artistId={artist} />;
}

// Public and component only: no loader, so nothing of it lands in the chunk every public page loads.
export const Route = createFileRoute("/$slug/book")({
  // As they come: the page looks both up in the studio's offer.
  validateSearch: (search: { service?: string; artist?: string }) => search,
  component: Book,
});
