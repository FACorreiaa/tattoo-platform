import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { validateGallerySearch } from "@/features/studio/gallerySearch.ts";
import { lastLoadFailed, loadStudioPage } from "@/features/studio/loadStudio.ts";
import { StudioRoute } from "@/features/studio/StudioPage.tsx";

const studioRoute = getRouteApi("/$slug/");

/** How long an answer is shown again without asking, as on the way back from a post. */
const FRESH_MS = 60_000;

function Studio(): ReactElement {
  return <StudioRoute lookup={studioRoute.useLoaderData()} />;
}

// Static routes (`/login`, `/app`, `/auth/verify`) rank above this one; `routing.test.ts` proves it.
export const Route = createFileRoute("/$slug/")({
  validateSearch: validateGallerySearch,
  loaderDeps: ({ search }) => search,
  // Blocking, so that a load that asks the API is never silent: the router would otherwise show an old
  // answer, ask behind it and call itself idle, with nothing pending on the page.
  loader: {
    handler: ({ params, deps, abortController }) => loadStudioPage(params.slug, deps, abortController.signal),
    staleReloadMode: "blocking",
  },
  staleTime: FRESH_MS,
  preloadStaleTime: FRESH_MS,
  // A failure is never fresh.
  shouldReload: ({ params, deps }) => lastLoadFailed(params.slug, deps) || undefined,
  component: Studio,
});
