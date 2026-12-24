import type { ReactElement } from "react";

import { LateOffer } from "@/features/booking/LateOffer.tsx";
import { PublicFooter } from "@/features/visitor/PublicFooter.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { MAIN_ID } from "@/ui/mainId.ts";

import { GuestSpots } from "./GuestSpots.tsx";
import { LateGallery } from "./LateGallery.tsx";
import type { PublicPostList, PublicStudio } from "./loadStudio.ts";
import { StudioHero } from "./StudioHero.tsx";
import { StudioLinks } from "./StudioLinks.tsx";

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
            <LateGallery slug={studio.slug} initial={posts} failure={failure} />
          </div>
        )}
        <LateOffer slug={studio.slug} />
      </main>
      <PublicFooter slug={studio.slug} studio={studio.name} counted="studio_page" />
    </div>
  );
}

export { StudioPage };
