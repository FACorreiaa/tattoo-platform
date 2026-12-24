import type { ReactElement } from "react";
import { lazy, Suspense } from "react";

import { MessagePage } from "@/features/public/MessagePage.tsx";
import { Preferences } from "@/features/theme/Preferences.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { MAIN_ID } from "@/ui/mainId.ts";

import { GuestSpots } from "./GuestSpots.tsx";
import type { PublicPostList, PublicStudio, StudioPageLookup } from "./loadStudio.ts";
import { StudioHero } from "./StudioHero.tsx";
import { StudioLinks } from "./StudioLinks.tsx";

// Its own chunk, fetched once the hero is on screen: the page's first load stays within its budget
// (tools/check-bundle.ts), and the "Ver mais" button's code is not paid for up front.
const Gallery = lazy(async () => {
  const module = await import("./Gallery.tsx");
  return { default: module.Gallery };
});

// What the studio sells and its policies: below the work, so fetched after it.
const Offer = lazy(async () => {
  const module = await import("@/features/booking/Offer.tsx");
  return { default: module.Offer };
});

// The visitor's part of the footer (the consent notice, "Deixar de partilhar"), in its own chunk: it asks
// who the visitor is after the page has painted, and costs the first load nothing but this stub.
const VisitorFooter = lazy(async () => {
  const module = await import("@/features/visitor/VisitorFooter.tsx");
  return { default: module.VisitorFooter };
});

/** `/{slug}`: the studio's public page. Phone first; visitors arrive from an Instagram bio link. */
function StudioPage({
  studio,
  posts,
  failure,
}: {
  studio: PublicStudio;
  posts: PublicPostList | undefined;
  failure: number | undefined;
}): ReactElement {
  useDocumentTitle(studio.name);
  const { bio, links, cover, logo } = studio.profile;
  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <main id={MAIN_ID} className="flex-1">
        <section aria-labelledby="studio-name">
          <StudioHero slug={studio.slug} name={studio.name} cover={cover} logo={logo} />
          <div className="mx-auto flex w-full max-w-page flex-col gap-12 px-4 pt-6 sm:px-6">
            {(bio !== "" || links.length > 0) && (
              <div className="flex max-w-(--container-prose) flex-col gap-4">
                {bio !== "" && <p className="text-lg whitespace-pre-line">{bio}</p>}
                <StudioLinks links={links} />
              </div>
            )}
            <GuestSpots spots={studio.guestSpots} />
          </div>
        </section>
        {/* A filter that matches nothing, or failed, still has a gallery: it is the way out. */}
        {(posts === undefined || posts.items.length > 0 || posts.applied.length > 0) && (
          <div className="mx-auto w-full max-w-page px-4 pt-16 sm:px-6">
            <Suspense>
              <Gallery slug={studio.slug} initial={posts} failure={failure} />
            </Suspense>
          </div>
        )}
        <Suspense>
          <Offer slug={studio.slug} />
        </Suspense>
      </main>
      <footer className="mx-auto flex w-full max-w-page flex-wrap items-start justify-end gap-4 px-4 pt-24 pb-8 sm:px-6">
        <Suspense>
          <VisitorFooter slug={studio.slug} studio={studio.name} />
        </Suspense>
        <Preferences />
      </footer>
    </div>
  );
}

/** The loader's answer: the studio with its first posts, or a localized "not found" for an unknown slug. */
function StudioRoute({ lookup }: { lookup: StudioPageLookup }): ReactElement {
  if (!lookup.found) {
    return <MessagePage title={m.studio_not_found_title()} body={m.studio_not_found_body()} />;
  }
  return <StudioPage studio={lookup.studio} posts={lookup.posts} failure={lookup.failure} />;
}

export { StudioRoute };
