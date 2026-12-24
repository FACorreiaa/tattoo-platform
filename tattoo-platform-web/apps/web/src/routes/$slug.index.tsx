import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { validateGallerySearch } from "@/features/studio/gallerySearch.ts";
import { lastLoadFailed, loadStudioPage } from "@/features/studio/loadStudio.ts";
import { StudioRoute } from "@/features/studio/StudioRoute.tsx";

const studioRoute = getRouteApi("/$slug/");

/** How long an answer is kept for the way back from one of the studio's posts. Leaving the console drops it (`router.tsx`). */
const KEPT_MS = 300_000;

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
  staleTime: KEPT_MS,
  preloadStaleTime: KEPT_MS,
  // A kept answer serves only someone coming from one of this studio's posts, and never a failure.
  // From anywhere else, between filters too, the address is asked for again: `true` says so, and
  // `undefined` leaves it to the stale time.
  shouldReload: ({ params, deps, context }) => {
    const fromPost = context.shownPath?.()?.startsWith(`/${params.slug}/p/`) === true;
    return !fromPost || lastLoadFailed(params.slug, deps) || undefined;
  },
  component: Studio,
});
